package sensorc1

// One-jail C1 development source path. An operator-pinned, previously
// accepted batch roster replaces repeated full frozen-archive audits.
// This reader has no SQL, RAM handoff, or acceptance authority.
import (
    "compress/gzip"
    "context"
    "crypto/sha256"
    "encoding/hex"
    "errors"
    "fmt"
    "io"
    "os"
    "path/filepath"
    "strings"
    "sync"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
)

// The caller MUST obtain the roster from independently accepted evidence,
// not from ingest claims or the unverified incoming source. The eventual
// native entry point must enforce read-only custody and pin the roster itself.
type LocalFrozenBatch struct {
    UUID, WireID, SHA256 string
    Bytes, Records int
}
type LocalFrozenSegment struct {
    RelativePath, SHA256 string
    SchemaVersion string `json:"SchemaVersion,omitempty"` // absent means historical profile
    StoredBytes, Records int64
    Batches []LocalFrozenBatch // original ordinal order, not SQL worker order
}
type LocalFrozenRoster struct {
    SensorID, SensorUUID, ManifestSHA256 string
    Files, Batches int
    Records int64
    Segments []LocalFrozenSegment
}

func localDigest(s string) bool {
    if len(s)!=64 || strings.ToLower(s)!=s {return false}
    _,err:=hex.DecodeString(s)
    return err==nil
}

// StreamLocalFrozen reads the accepted archive once in bounded original
// batches. Each batch's byte hash and historical identity must agree with
// the accepted roster BEFORE projection and admission. No ValidatePrepared
// re-projection, full source cache, or JSON serialization is needed in the
// local trust domain. The sink must bound outstanding memory and drain its
// SQL workers; success here is NOT durable SQL or independent B acceptance.
func StreamLocalFrozen(ctx context.Context, root string, roster LocalFrozenRoster,
    expectedManifest string, emit func(sensorsor.BatchSQL) error)(FrozenSummary,error) {
    return StreamLocalFrozenParallel(ctx,root,roster,expectedManifest,1,emit)
}

// StreamLocalFrozenParallel separates bounded segment reading from parallel
// batch preparation. Original ordinal identities are retained; arrival order
// within or across segments is not a source checkpoint. The sink must
// be safe for concurrent admission and provide bounded backpressure.
func StreamLocalFrozenParallel(ctx context.Context,root string,roster LocalFrozenRoster,
    expectedManifest string,workers int,emit func(sensorsor.BatchSQL)error)(FrozenSummary,error){
    return streamLocalFrozenParallel(ctx,root,roster,expectedManifest,workers,0,false,emit)
}

func streamLocalFrozenParallel(ctx context.Context,root string,roster LocalFrozenRoster,
    expectedManifest string,workers,prepareMax int,native bool,emit func(sensorsor.BatchSQL)error,downstreamBlocked ...func()int)(FrozenSummary,error){
    if emit==nil||workers<1||workers>32||prepareMax<0||prepareMax>32{return FrozenSummary{},errors.New("C1 local frozen: invalid worker or emit configuration")}
    summary,err:=validateLocalFrozenInventory(ctx,root,roster,expectedManifest)
    if err!=nil{return summary,err}
    // A gzip stream is sequential, but projection of its already bounded
    // original batches is independent. Keep a separate global raw queue
    // and preparation pool so the last large segment can occupy all
    // preparation workers. No file is reopened or decoded twice.
    ctx,cancel:=context.WithCancel(ctx)
    defer cancel()
    jobs:=make(chan LocalFrozenSegment,workers)
    preparers:=prepareMax
    if preparers==0{
        preparers=min(workers*2,32)
        if workers==1{preparers=1} // legacy serial wrapper
    }
    // Worker ceilings and outstanding payload capacity are separate budgets.
    rawJobs:=make(chan localRawBatch,min(preparers,16))
    var mu sync.Mutex
    var firstErr error
    fail:=func(e error){
        mu.Lock()
        if firstErr==nil{firstErr=e;cancel()}
        mu.Unlock()
    }
    group:=newLocalAdaptiveGroup(ctx,1,preparers,func()int{
        // Existing preparers still drain every source batch. Do not add
        // upstream workers when finished projections are already blocked
        // on SQL admission. The SQL pool sees those waiting producers.
        if len(downstreamBlocked)>0&&downstreamBlocked[0]!=nil&&downstreamBlocked[0]()>0{return 0}
        return len(rawJobs)
    },func(retire <-chan struct{},setBusy func(bool)){
        for {
            if localRetired(retire){return}
            select{
            case <-ctx.Done():return
            case <-retire:return
            case job,ok:=<-rawJobs:
                if !ok{return}
                if ctx.Err()!=nil{return}
                began:=time.Now()
                setBusy(true)
                plan,e:=prepareLocalRawBatch(roster,job,native)
                prepTime:=time.Since(began)
                began=time.Now()
                if e==nil{e=emit(plan)}
                setBusy(false)
                waitTime:=time.Since(began)
                if e!=nil{fail(fmt.Errorf("C1 local frozen batch %s: %w",job.batch.UUID,e));return}
                mu.Lock()
                summary.Batches++
                summary.Records+=int64(job.batch.Records)
                summary.ByStream[job.stream]+=int64(job.batch.Records)
                summary.LocalPrepareTime+=prepTime
                summary.LocalAdmissionTime+=waitTime
                mu.Unlock()
            }
        }
    })
    if workers>len(roster.Segments){workers=len(roster.Segments)}
    readers:=newLocalAdaptiveGroup(ctx,1,workers,func()int{
        if len(rawJobs)>=cap(rawJobs){return 0}
        return len(jobs)
    },func(retire <-chan struct{},setBusy func(bool)){
            for {
                if localRetired(retire){return}
                var s LocalFrozenSegment
                select{
                case <-ctx.Done():return
                case <-retire:return
                case next,ok:=<-jobs:
                    if !ok{return};s=next
                }
                if ctx.Err()!=nil{return}
                setBusy(true)
                stream,e:=frozenStream(root,filepath.Join(root,s.RelativePath))
                if e==nil{
                    e=readLocalFrozenSegment(ctx,root,s,stream,func(job localRawBatch)error{
                        select{
                        case <-ctx.Done():return ctx.Err()
                        case rawJobs<-job:
                        }
                        mu.Lock()
                        summary.LocalReadTime+=job.readTime
                        if depth:=len(rawJobs);depth>summary.LocalPeakRawQueue{summary.LocalPeakRawQueue=depth}
                        mu.Unlock()
                        return nil
                    })
                }
                setBusy(false)
                if e!=nil{fail(fmt.Errorf("C1 local frozen %s: %w",s.RelativePath,e));return}
                mu.Lock()
                summary.Files++
                mu.Unlock()
            }
    })
    dispatch:
    for _,s:=range roster.Segments{
        select{
        case <-ctx.Done():break dispatch
        case jobs<-s:
        }
    }
    close(jobs)
    readerStats:=readers.drain()
    summary.LocalReaderWorkers=readerStats.Peak
    close(rawJobs)
    stats:=group.drain()
    summary.LocalPreparationWorkers=stats.Peak
    if firstErr!=nil{return summary,firstErr}
    if err:=ctx.Err();err!=nil{return summary,err}
    if summary.Files!=roster.Files || summary.Batches!=roster.Batches || summary.Records!=roster.Records {
        return summary,errors.New("C1 local frozen: incomplete source reconciliation")
    }
    return summary,nil
}

type localRawBatch struct {
    segment LocalFrozenSegment
    batch LocalFrozenBatch
    stream sensoringest.Stream
    path string
    preservedAt time.Time
    ordinal int64
    payload []byte
    verifiedDigest string // computed against pinned roster before ownership transfer
    readTime time.Duration
}

func prepareLocalRawBatch(r LocalFrozenRoster,j localRawBatch,native bool)(sensorsor.BatchSQL,error){
    var zero sensorsor.BatchSQL
    b,s:=j.batch,j.segment
    version,err:=localSegmentVersion(j.stream,s.SchemaVersion);if err!=nil{return zero,err}
    prepared,err:=prepareWithVerifiedDigest(Input{SensorID:r.SensorID,SensorUUID:r.SensorUUID,Stream:j.stream,
        SchemaVersion:version,WireBatchID:b.WireID,BatchUUID:b.UUID,
        SegmentOrdinalStart:j.ordinal,Payload:j.payload},native,j.verifiedDigest)
    if err!=nil{return zero,err}
    if prepared.Evidence.Count!=b.Records||prepared.PayloadSHA256!=b.SHA256{return zero,errors.New("original batch identity/count mismatch")}
    plan:=sensorsor.BatchSQL{
        SensorUUID:r.SensorUUID,SegmentUUID:sensorsor.ID("frozen-import-segment-v1",r.SensorUUID,string(j.stream),s.SHA256),
        BatchUUID:b.UUID,Stream:string(j.stream),WireBatchID:b.WireID,SchemaVersion:version,
        SegmentFilename:filepath.Base(j.path),SegmentSHA:s.SHA256,SegmentReference:j.path,
        SegmentBytes:s.StoredBytes,SegmentRecords:s.Records,SHA:b.SHA256,
        Reference:fmt.Sprintf("frozen-replay:%s#%s",j.path,b.WireID),
        Bytes:b.Bytes,PreservedAt:j.preservedAt,Evidence:prepared.Evidence,
    }
    if err:=plan.Validate();err!=nil{return zero,err}
    return plan,nil
}

func readLocalFrozenSegment(ctx context.Context,root string,s LocalFrozenSegment,
    stream sensoringest.Stream,emit func(localRawBatch)error)error{
    return readLocalFrozenSegmentWithAdmission(ctx,root,s,stream,emit,nil)
}

func readLocalFrozenSegmentWithAdmission(ctx context.Context,root string,s LocalFrozenSegment,
    stream sensoringest.Stream,emit func(localRawBatch)error,admit func(context.Context)(func(),error))error{
    return readLocalFrozenSegmentOwned(ctx,root,s,stream,emit,admit,true)
}

// Receiver custody verifies the pinned digest itself before publishing.
// Legacy A source reads still verify before handing an owned raw batch off.
func readLocalFrozenSegmentOwned(ctx context.Context,root string,s LocalFrozenSegment,
    stream sensoringest.Stream,emit func(localRawBatch)error,admit func(context.Context)(func(),error),verifyBeforeEmit bool)error{
    path:=filepath.Join(root,s.RelativePath)
    before,err:=os.Lstat(path);if err!=nil{return err}
    if !before.Mode().IsRegular() || before.Size()!=s.StoredBytes{return errors.New("source changed before open")}
    f,err:=os.Open(path);if err!=nil{return err};defer f.Close()
    info,err:=f.Stat();if err!=nil{return err}
    if !os.SameFile(before,info)||info.Size()!=s.StoredBytes{return errors.New("source replaced during open")}
    hash:=sha256.New()
    var input io.Reader=io.TeeReader(f,hash)
    if strings.HasSuffix(path,".jsonl.gz"){
        gz,e:=gzip.NewReader(input);if e!=nil{return e};defer gz.Close()
        input=gz
    }
    ordinal:=int64(1)
    for _,b:=range s.Batches{
        if err:=ctx.Err();err!=nil{return err}
        err:=func()error{
            if admit!=nil{
                release,e:=admit(ctx);if e!=nil{return e}
                defer release()
            }
            began:=time.Now()
            raw:=make([]byte,b.Bytes)
            if _,err:=io.ReadFull(input,raw);err!=nil{return err}
            digest:=""
            if verifyBeforeEmit{
                h:=sha256.Sum256(raw)
                digest=hex.EncodeToString(h[:])
                if digest!=b.SHA256{return errors.New("original batch digest mismatch before admission")}
            }
            if err:=emit(localRawBatch{segment:s,batch:b,stream:stream,path:path,preservedAt:info.ModTime().UTC(),
                ordinal:ordinal,payload:raw,verifiedDigest:digest,readTime:time.Since(began)});err!=nil{return err}
            return nil
        }()
        if err!=nil{return err}
        ordinal+=int64(b.Records)
    }
    var extra [1]byte
    if n,e:=io.ReadFull(input,extra[:]);n!=0||e!=io.EOF{return errors.New("unexpected trailing source bytes or gzip failure")}
    if hex.EncodeToString(hash.Sum(nil))!=s.SHA256{return errors.New("stored segment digest mismatch")}
    after,err:=os.Lstat(path);if err!=nil{return err}
    if !os.SameFile(info,after)||info.Size()!=after.Size()||!info.ModTime().Equal(after.ModTime()){
        return errors.New("source changed during replay")
    }
    return nil
}

// Validate only the pinned roster, deterministic identities, source path and
// stored lengths. No JSONL decompression or record projection. This is a
// metadata trust check, not a cryptographic revalidation of source contents.
func validateLocalFrozenRoster(ctx context.Context,root string,roster LocalFrozenRoster,expectedManifest string)(FrozenSummary,error){
    summary:=FrozenSummary{ByStream:map[sensoringest.Stream]int64{},
        StoredSHA256:map[string]string{}}
    if ctx==nil || !filepath.IsAbs(root) ||
        !safeID.MatchString(roster.SensorID) || !uuidPattern.MatchString(roster.SensorUUID) ||
        !localDigest(expectedManifest) || roster.ManifestSHA256!=expectedManifest ||
        roster.Files<1 || roster.Batches<1 || roster.Records<1 ||
        roster.Files!=len(roster.Segments) {
        return summary,errors.New("C1 local frozen: invalid accepted roster or pin")
    }
    files:=map[string]LocalFrozenSegment{}
    batches:=map[string]bool{}
    var total int64
    for _,s:=range roster.Segments {
        if err:=ctx.Err();err!=nil{return summary,err}
        rel:=s.RelativePath
        if rel=="." || rel=="" || filepath.IsAbs(rel) || filepath.ToSlash(filepath.Clean(rel))!=rel ||
            strings.HasPrefix(rel,"../") || rel==".." || strings.ContainsAny(rel,"\\\r\n\x00") ||
            !localDigest(s.SHA256) || s.StoredBytes<1 || s.Records<1 || len(s.Batches)==0 {
            return summary,fmt.Errorf("C1 local frozen: invalid segment %q",rel)
        }
        if _,exists:=files[rel];exists{return summary,errors.New("C1 local frozen: duplicate segment")}
        stream,err:=frozenStream(root,filepath.Join(root,rel))
        if err!=nil{return summary,err}
        if _,err=localSegmentVersion(stream,s.SchemaVersion);err!=nil{return summary,err}
        if !strings.HasSuffix(rel,".jsonl.gz") && !strings.HasSuffix(rel,".jsonl.active"){
            return summary,errors.New("C1 local frozen: unsupported source extension")
        }
        var count int64
        for i,b:=range s.Batches {
            wire:=fmt.Sprintf("frozen-v1-%s-%04d",s.SHA256[:32],i+1)
            id:=sensorsor.ID("frozen-import-batch-v1",roster.SensorUUID,string(stream),wire)
            if b.WireID!=wire || b.UUID!=id || batches[id] ||
                !localDigest(b.SHA256) || b.Bytes<1 || b.Bytes>FrozenChunkBytes ||
                b.Records<1 || b.Records>FrozenChunkRecords ||
                int64(b.Records)>s.Records-count {
                return summary,fmt.Errorf("C1 local frozen: invalid accepted batch %s/%d",rel,i+1)
            }
            batches[id]=true
            count+=int64(b.Records)
        }
        if count!=s.Records || count>roster.Records-total {
            return summary,errors.New("C1 local frozen: segment count mismatch")
        }
        total+=count
        files[rel]=s
        summary.StoredSHA256[rel]=s.SHA256
    }
    if total!=roster.Records || len(batches)!=roster.Batches {
        return summary,errors.New("C1 local frozen: roster totals mismatch")
    }
    digest,err:=FrozenArchiveFingerprint(summary)
    if err!=nil || digest!=expectedManifest {
        return summary,errors.New("C1 local frozen: accepted file manifest mismatch")
    }
    return summary,nil
}

func validateLocalFrozenInventory(ctx context.Context,root string,roster LocalFrozenRoster,expectedManifest string)(FrozenSummary,error){
    summary,err:=validateLocalFrozenRoster(ctx,root,roster,expectedManifest);if err!=nil{return summary,err}
    files:=map[string]LocalFrozenSegment{}
    for _,s:=range roster.Segments{files[s.RelativePath]=s}
    // Metadata-only inventory: no decompression, hashing or projection here.
    seen:=map[string]bool{}
    err=filepath.WalkDir(root,func(path string,d os.DirEntry,e error)error{
        if e!=nil{return e}
        if d.IsDir(){return nil}
        if !d.Type().IsRegular(){return fmt.Errorf("C1 local frozen: nonregular archive entry %s",path)}
        rel,e:=filepath.Rel(root,path);if e!=nil{return e}
        rel=filepath.ToSlash(rel)
        s,ok:=files[rel]
        if !ok {
            base:=filepath.Base(path)
            if strings.Contains(base,".jsonl")||strings.HasPrefix(base,"observations-")||
                strings.HasPrefix(base,"conntrack-")||strings.HasPrefix(base,"endpoint-identity-")||
                strings.HasPrefix(base,"health-"){
                return fmt.Errorf("C1 local frozen: unexpected evidence file %s",rel)
            }
            return nil
        }
        info,e:=d.Info();if e!=nil{return e}
        if info.Size()!=s.StoredBytes{return fmt.Errorf("C1 local frozen: stored length differs %s",rel)}
        seen[rel]=true
        return nil
    })
    if err!=nil{return summary,err}
    if len(seen)!=len(files){return summary,errors.New("C1 local frozen: missing accepted segment")}
    return summary,nil
}

