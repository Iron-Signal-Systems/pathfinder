package sensorc1

// C1 consumes only receiver-published raw READY objects. Historical
// roster metadata preserves original segment identities for this finite
// development run; it is not the authority for receiver timestamps.
import (
    "context"
    "bytes"
    "encoding/hex"
    "io"
    "errors"
    "fmt"
    "os"
    "path/filepath"
    "sync"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/go/internal/sensoringest"
    "github.com/Iron-Signal-Systems/pathfinder/go/internal/sensorsor"
)

type receiverReadyOriginal struct{
    segment *localReadySegment
    batch localReadyBatch
    key string
}
func receiverReadyOriginals(dir string,r LocalFrozenRoster)([]receiverReadyOriginal,error){
    segments,err:=localReadySegments(dir,r);if err!=nil{return nil,err}
    out:=make([]receiverReadyOriginal,0,r.Batches)
    for _,s:=range segments{
        s.receiverDir=dir
        for _,b:=range s.Batches{
            key,e:=sensoringest.ReadyKey(r.SensorID,s.stream,b.WireID);if e!=nil{return nil,e}
            out=append(out,receiverReadyOriginal{segment:s,batch:s.pending[b.UUID],key:key})
        }
    }
    return out,nil
}
func receiverSegmentReference(s *localReadySegment)string{
    return "receiver-archive:"+s.SHA256+"/"+filepath.Base(s.RelativePath)
}
func receiverBatchReference(key string)string{return "receiver-ready:"+key}
func checkReceiverReceipt(r LocalFrozenRoster,s *localReadySegment,b localReadyBatch,p sensoringest.ReadyReceipt)error{
    if p.SensorID!=r.SensorID||p.Stream!=s.stream||p.BatchID!=b.WireID||p.SchemaVersion!=s.version||p.SHA256!=b.SHA256||p.RecordCount!=b.Records||p.PayloadBytes!=b.Bytes{
        return errors.New("C1 receiver READY: receipt differs from pinned original")
    }
    return nil
}
func prepareReceiverReady(r LocalFrozenRoster,j receiverReadyOriginal)(sensorsor.BatchSQL,error){
    var zero sensorsor.BatchSQL
    p,body,err:=sensoringest.ReadReady(j.segment.receiverDir,j.key);if err!=nil{return zero,err}
    if err=checkReceiverReceipt(r,j.segment,j.batch,p);err!=nil{return zero,err}
    s,b:=j.segment,j.batch
    prepared,err:=prepareWithVerifiedDigest(Input{SensorID:r.SensorID,SensorUUID:r.SensorUUID,Stream:s.stream,SchemaVersion:p.SchemaVersion,WireBatchID:b.WireID,BatchUUID:b.UUID,SegmentOrdinalStart:b.start,Payload:body},true,p.SHA256)
    if err!=nil{return zero,err}
    if prepared.Evidence.Count!=p.RecordCount{return zero,errors.New("C1 receiver READY: projection count mismatch")}
    plan:=sensorsor.BatchSQL{SensorUUID:r.SensorUUID,SegmentUUID:s.id,BatchUUID:b.UUID,Stream:string(s.stream),WireBatchID:b.WireID,SchemaVersion:p.SchemaVersion,SegmentFilename:filepath.Base(s.RelativePath),SegmentSHA:s.SHA256,SegmentReference:receiverSegmentReference(s),SegmentBytes:s.StoredBytes,SegmentRecords:s.Records,SHA:p.SHA256,Reference:receiverBatchReference(j.key),Bytes:p.PayloadBytes,PreservedAt:p.PreservedAt,Evidence:prepared.Evidence}
    if err=plan.Validate();err!=nil{return zero,err}
    return plan,nil
}

// Dispatch only published originals. No workers block waiting for receiver
// custody. The same downstream admission credits and adaptive SQL pool
// used in benchmark 12 bound projection and SQL work.
func streamReceiverReady(parent context.Context,dir string,r LocalFrozenRoster,manifest string,prepareMax int,maxWait time.Duration,emit func(sensorsor.BatchSQL)error,blocked func()int,creditOptions ...*localSourceCredits)(FrozenSummary,error){
    if parent==nil||prepareMax<1||prepareMax>32||maxWait<=0||emit==nil{return FrozenSummary{},errors.New("invalid receiver READY source configuration")}
    var credits *localSourceCredits
    if len(creditOptions)>0{credits=creditOptions[0]}
    summary,err:=validateLocalFrozenRoster(parent,dir,r,manifest);if err!=nil{return summary,err}
    originals,err:=receiverReadyOriginals(dir,r);if err!=nil{return summary,err}
    ctx,cancel:=context.WithCancel(parent);defer cancel()
    jobs:=make(chan receiverReadyOriginal,min(prepareMax,16))
    var mu sync.Mutex
    var firstErr error
    fail:=func(e error){mu.Lock();if firstErr==nil{firstErr=e;cancel()};mu.Unlock()}
    admission:=newPreparationAdmission(prepareMax,localHostCPU,blocked)
    workers:=newLocalAdaptiveGroup(ctx,1,prepareMax,func()int{if blocked!=nil&&blocked()>0{return 0};return len(jobs)},func(retire <-chan struct{},busy func(bool)){
        for{
            if localRetired(retire){return}
            select{
            case <-ctx.Done():return
            case <-retire:return
            case j,ok:=<-jobs:
                if !ok{return}
                busy(true)
                if credits!=nil{if e:=credits.reserve(ctx,j.batch.Records,j.batch.Bytes);e!=nil{busy(false);fail(e);return}}
                release,e:=admission.acquire(ctx)
                if e!=nil{if credits!=nil{_ = credits.release(j.batch.Records,j.batch.Bytes)};busy(false);fail(e);return}
                began:=time.Now()
                plan,e:=prepareReceiverReady(r,j)
                prep:=time.Since(began)
                began=time.Now()
                // Admission includes typed SQL normalization. Hold the
                // per-original preparation permit through that work and
                // transfer; a blocked admission must not start more work.
                if e==nil{e=emit(plan)}
                release()
                busy(false)
                if e!=nil{if credits!=nil{_ = credits.release(j.batch.Records,j.batch.Bytes)};fail(fmt.Errorf("C1 READY %s: %w",j.key,e));return}
                mu.Lock()
                summary.Batches++;summary.Records+=int64(j.batch.Records);summary.ByStream[j.segment.stream]+=int64(j.batch.Records)
                summary.LocalPrepareTime+=prep;summary.LocalAdmissionTime+=time.Since(began)
                mu.Unlock()
            }
        }
    })
    dispatch:=func()error{
        pending:=make(map[string]receiverReadyOriginal,len(originals))
        for _,j:=range originals{pending[j.key]=j}
        last:=time.Now()
        var lastReconcile time.Time
        var offset int64
        send:=func(j receiverReadyOriginal)error{
            _,e:=os.Lstat(filepath.Join(dir,j.key+".ready.json"))
            if errors.Is(e,os.ErrNotExist){return nil}
            if e!=nil{return e}
            select{case <-ctx.Done():return ctx.Err();case jobs<-j:}
            delete(pending,j.key)
            last=time.Now()
            mu.Lock();summary.LocalPeakRawQueue=max(summary.LocalPeakRawQueue,len(jobs));mu.Unlock()
            return nil
        }
        for len(pending)>0{
            keys,next,available:=receiverHintKeys(dir,offset)
            offset=next
            for _,key:=range keys{
                if j,ok:=pending[key];ok{if e:=send(j);e!=nil{return e}}
            }
            interval:=5*time.Second
            if !available{interval=time.Second}
            // READY files remain authoritative. Reconcile initially
            // and periodically, including after a missing/truncated hint.
            if time.Since(lastReconcile)>=interval{
                for _,j:=range originals{
                    if _,ok:=pending[j.key];ok{if e:=send(j);e!=nil{return e}}
                }
                lastReconcile=time.Now()
            }
            if len(pending)==0{break}
            if time.Since(last)>maxWait{return errors.New("C1 receiver READY: no published custody progress within deadline")}
            timer:=time.NewTimer(100*time.Millisecond)
            select{case <-ctx.Done():timer.Stop();return ctx.Err();case <-timer.C:}
        }
        return nil
    }
    if e:=dispatch();e!=nil{fail(e)}
    close(jobs)
    stats:=workers.drain()
    summary.LocalPreparationWorkers=stats.Peak
    if firstErr!=nil{return summary,firstErr}
    if err=parent.Err();err!=nil{return summary,err}
    if summary.Records!=r.Records||summary.Batches!=r.Batches{return summary,errors.New("C1 receiver READY: incomplete source reconciliation")}
    summary.Files=r.Files
    return summary,nil
}

func RunLocalReceiverWriter(ctx context.Context,dir string,r LocalFrozenRoster,manifest,socket,role,authorization string,maxWait time.Duration,o LocalPoolOptions)(FrozenSummary,LocalPoolMetrics,error){
    var summary FrozenSummary
    if authorization!=CloneWriteAuthorization||o.PreparationWorkers<1||o.PreparationWorkers>32||o.BulkGroupRecords<=0{return summary,LocalPoolMetrics{},errors.New("receiver READY writer requires explicit clone authorization and bulk pool")}
    credits:=newLocalSourceCredits(localBulkBudgetRecords,localBulkBudgetSourceBytes)
    source:=func(c context.Context,emit func(sensorsor.BatchSQL)error,blocked func()int)error{
        var e error
        summary,e=streamReceiverReady(c,dir,r,manifest,o.PreparationWorkers,maxWait,emit,blocked,credits)
        return e
    }
    limits:=defaultLocalBulkLimits();limits.Records=o.BulkGroupRecords
    metrics,err:=runLocalBulkPoolWithCredits(ctx,o,limits,func(c context.Context)(localBulkCommitter,error){return OpenLocalPGWriter(c,socket,role,authorization)},source,credits)
    return summary,metrics,err
}


// Consume only complete, bounded hint lines from the receiver-owned
// append-only advisory file. Missing or malformed hints never suppress
// durable reconciliation. No payload bytes are read here.
func receiverHintKeys(dir string,offset int64)(keys []string,next int64,available bool){
    path:=filepath.Join(dir,sensoringest.ReadyHintFilename)
    info,err:=os.Lstat(path)
    if err!=nil||!info.Mode().IsRegular()||info.Mode().Perm()!=0640{return nil,0,false}
    if offset<0||offset>info.Size(){offset=0}
    if offset==info.Size(){return nil,offset,true}
    f,err:=os.Open(path);if err!=nil{return nil,0,false}
    defer f.Close()
    opened,err:=f.Stat();if err!=nil||!os.SameFile(info,opened){return nil,0,false}
    if _,err=f.Seek(offset,io.SeekStart);err!=nil{return nil,0,false}
    raw,err:=io.ReadAll(io.LimitReader(f,128<<10));if err!=nil{return nil,offset,false}
    end:=bytes.LastIndexByte(raw,'\n')
    if end<0{
        if len(raw)==128<<10{return nil,offset+int64(len(raw)),false}
        return nil,offset,true
    }
    for _,line:=range bytes.Split(raw[:end],[]byte{'\n'}){
        if len(line)!=64{continue}
        var decoded [32]byte
        if _,err=hex.Decode(decoded[:],line);err==nil&&hex.EncodeToString(decoded[:])==string(line){keys=append(keys,string(line))}
    }
    return keys,offset+int64(end+1),true
}
