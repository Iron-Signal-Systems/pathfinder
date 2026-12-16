// Finite development processing retained exclusively for regression coverage.
package sensorc1

// Independent local B runner. This must execute in a separate OS process
// under the read-only SQL identity. The caller must supply the original
// pinned roster and read-only archive, never writer-generated plans.
import (
    "context"
    "errors"
    "fmt"
    "sync"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
)

type LocalBOptions struct {
    ReaderWorkers, SQLWorkers int
    PreparationWorkers int // zero retains legacy reader-derived ceiling
    MinSQLWorkers int // zero selects one; SQLWorkers is the ceiling
    Poll, MaxWait time.Duration
}

type LocalBResult struct {
    Source FrozenSummary
    VerifiedBatches,VerifiedRecords int64
    Elapsed time.Duration
    WorkersOpened,PeakWorkers,WorkersRetired int
}

type localBWorker interface {
    VerifyCommitted(context.Context,sensorsor.BatchSQL,time.Duration,time.Duration)error
    VerifyFinalCatalog(context.Context)error
    Close(context.Context)error
}

func RunLocalFrozenB(ctx context.Context,root string,roster LocalFrozenRoster,manifest,socket,role string,
    o LocalBOptions,onProgress func(BVerificationProgress))(LocalBResult,error){
    return runLocalFrozenB(ctx,root,roster,manifest,o,onProgress,func(c context.Context)(localBWorker,error){
        return OpenLocalPGVerifier(c,socket,role)
    })
}

func runLocalFrozenB(parent context.Context,root string,roster LocalFrozenRoster,manifest string,
    o LocalBOptions,onProgress func(BVerificationProgress),factory func(context.Context)(localBWorker,error))(result LocalBResult,err error){
    if o.MinSQLWorkers==0{o.MinSQLWorkers=1}
    if o.PreparationWorkers==0{o.PreparationWorkers=min(o.ReaderWorkers*2,8)}
    if parent==nil||factory==nil||o.ReaderWorkers<1||o.ReaderWorkers>32||o.PreparationWorkers<0||o.PreparationWorkers>32||o.MinSQLWorkers<1||o.SQLWorkers<o.MinSQLWorkers||o.SQLWorkers>32||
        o.Poll<=0||o.MaxWait<o.Poll{return result,errors.New("C1 local B: invalid bounded reader/SQL worker options")}
    ctx,cancel:=context.WithCancel(parent)
    defer cancel()
    began:=time.Now()
    var mu sync.Mutex
    var failure error
    fail:=func(e error){
        if e==nil{return}
        mu.Lock()
        if failure==nil{failure=e;cancel()}
        mu.Unlock()
    }
    jobs:=make(chan sensorsor.BatchSQL,min(o.SQLWorkers,8))
    group:=newLocalAdaptiveGroup(ctx,o.MinSQLWorkers,o.SQLWorkers,func()int{return len(jobs)},func(retire <-chan struct{},setBusy func(bool)){
            worker,e:=factory(ctx)
            if e!=nil{fail(e);return}
            if worker==nil{fail(errors.New("C1 local B: nil verifier worker"));return}
            defer func(){
                closeCtx,closeCancel:=context.WithTimeout(context.Background(),10*time.Second)
                defer closeCancel()
                if e:=worker.Close(closeCtx);e!=nil{fail(e)}
            }()
            for {
                if localRetired(retire){return}
                select{
                case <-ctx.Done():return
                case <-retire:return
                case plan,ok:=<-jobs:
                    if !ok{
                        if ctx.Err()==nil{fail(worker.VerifyFinalCatalog(ctx))}
                        return
                    }
                    setBusy(true)
                    e=worker.VerifyCommitted(ctx,plan,o.Poll,o.MaxWait)
                    setBusy(false)
                    if e!=nil{
                        fail(fmt.Errorf("C1 local B batch %s: %w",plan.BatchUUID,e))
                        return
                    }
                    // A single ordered progress publication prevents
                    // older totals appearing after newer worker results.
                    mu.Lock()
                    result.VerifiedBatches++
                    result.VerifiedRecords+=int64(plan.Evidence.Count)
                    if onProgress!=nil&&(result.VerifiedBatches%10==0||result.VerifiedRecords==roster.Records){
                        onProgress(BVerificationProgress{Batches:result.VerifiedBatches,
                            Records:result.VerifiedRecords,ExpectedRecords:roster.Records,Elapsed:time.Since(began)})
                    }
                    mu.Unlock()
                }
            }
    })
    summary,e:=streamLocalFrozenParallel(ctx,root,roster,manifest,o.ReaderWorkers,o.PreparationWorkers,true,func(plan sensorsor.BatchSQL)error{
        select{case <-ctx.Done():return ctx.Err();case jobs<-plan:return nil}
    })
    if e!=nil{fail(e)}
    close(jobs)
    stats:=group.drain()
    result.WorkersOpened=stats.Started
    result.PeakWorkers=stats.Peak
    result.WorkersRetired=stats.Retired
    result.Source=summary
    result.Elapsed=time.Since(began)
    if failure!=nil{return result,failure}
    if err=parent.Err();err!=nil{return result,err}
    if summary.Batches!=roster.Batches||summary.Records!=roster.Records||
        int64(summary.Batches)!=result.VerifiedBatches||summary.Records!=result.VerifiedRecords{
        return result,errors.New("C1 local B: incomplete source and SQL reconciliation")
    }
    return result,nil
}
