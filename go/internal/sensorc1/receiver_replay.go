package sensorc1

// Historical source adapter for the RECEIVER process, not C1. Both live
// authenticated HTTP batches and this explicitly operator-pinned offline
// replay use ReadyCustody.Preserve. No projection or SQL is performed.
import (
    "context"
    "errors"
    "fmt"
    "path/filepath"
    "strings"
    "sync"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/go/internal/sensoringest"
)

func ReplayFrozenToReceiver(parent context.Context,root string,r LocalFrozenRoster,manifest string,store *sensoringest.ReadyCustody,maxReaders int,onReady func(sensoringest.CustodyReceipt),feedbackPath ...string)(FrozenSummary,error){
    if parent==nil||store==nil||maxReaders<1||maxReaders>32{return FrozenSummary{},errors.New("receiver replay: invalid source or reader configuration")}
    summary,err:=validateLocalFrozenInventory(parent,root,r,manifest);if err!=nil{return summary,err}
    for _,s:=range r.Segments{if !strings.HasSuffix(s.RelativePath,".jsonl.gz"){return summary,errors.New("receiver replay: only sealed gzip custody permitted")}}
    ctx,cancel:=context.WithCancel(parent);defer cancel()
    jobs:=make(chan LocalFrozenSegment,len(r.Segments))
    var mu sync.Mutex
    var firstErr error
    fail:=func(e error){mu.Lock();if firstErr==nil{firstErr=e;cancel()};mu.Unlock()}
    admission:=newReceiverReplayAdmission(maxReaders,localHostCPU)
    if len(feedbackPath)>0&&feedbackPath[0]!="" {
        admission.backlog=func()(int64,bool){return readReplayBacklog(feedbackPath[0],time.Now(),r.Records)}
    }
    readers:=newLocalAdaptiveGroup(ctx,1,min(maxReaders,len(r.Segments)),func()int{return len(jobs)},func(retire <-chan struct{},busy func(bool)){
        for{
            if localRetired(retire){return}
            select{
            case <-ctx.Done():return
            case <-retire:return
            case s,ok:=<-jobs:
                if !ok{return}
                busy(true)
                stream,e:=frozenStream(root,filepath.Join(root,s.RelativePath))
                if e==nil{
                    e=readLocalFrozenSegmentOwned(ctx,root,s,stream,func(j localRawBatch)error{
                        version:=map[sensoringest.Stream]string{sensoringest.Observations:"5",sensoringest.Conntrack:"1",sensoringest.Identity:"1",sensoringest.Health:"2"}[stream]
                        receipt,e:=store.PreservePinned(sensoringest.Batch{SensorID:r.SensorID,Stream:stream,SchemaVersion:version,BatchID:j.batch.WireID,Payload:j.payload},j.batch.SHA256,j.batch.Records)
                        if e!=nil{return e}
                        if receipt.SHA256!=j.batch.SHA256||receipt.RecordCount!=j.batch.Records{return errors.New("receiver replay: receipt differs from independent source pin")}
                        mu.Lock()
                        summary.Batches++;summary.Records+=int64(receipt.RecordCount);summary.ByStream[stream]+=int64(receipt.RecordCount);summary.LocalReadTime+=j.readTime
                        if onReady!=nil{onReady(receipt)}
                        mu.Unlock()
                        return nil
                    },admission.acquire,false)
                }
                busy(false)
                if e!=nil{fail(fmt.Errorf("receiver replay %s: %w",s.RelativePath,e));return}
                mu.Lock();summary.Files++;mu.Unlock()
            }
        }
    })
    send:
    for _,s:=range r.Segments{select{case <-ctx.Done():break send;case jobs<-s:}}
    close(jobs)
    stats:=readers.drain()
    summary.LocalReaderWorkers=stats.Peak
    if firstErr!=nil{return summary,firstErr}
    if err=parent.Err();err!=nil{return summary,err}
    if summary.Files!=r.Files||summary.Batches!=r.Batches||summary.Records!=r.Records{return summary,errors.New("receiver replay: incomplete source reconciliation")}
    return summary,nil
}
