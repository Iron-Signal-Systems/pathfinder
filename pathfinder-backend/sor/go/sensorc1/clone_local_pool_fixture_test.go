// Finite development processing retained exclusively for regression coverage.
package sensorc1

// One-jail C1 bounded family dispatcher. All work stays in the SoR process;
// Each active SQL worker owns a persistent connection. Excess workers retire
// cooperatively after their current batch under shared-host pressure or idle gaps.
import (
    "context"
    "errors"
    "fmt"
    "sync"
    "sync/atomic"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
)

type LocalCommitWorker interface {
    Commit(context.Context,sensorsor.BatchSQL)(LocalCommitResult,error)
    Close(context.Context)error
}
type LocalWorkerFactory func(context.Context)(LocalCommitWorker,error)
type LocalPlanSource func(context.Context,func(sensorsor.BatchSQL)error)error

type LocalPoolOptions struct {
    MinWorkers,MaxWorkers int
    QueuePerFamily int
    PreparationWorkers int // zero retains legacy reader-derived ceiling
    BulkGroupRecords int // explicit opt-in; zero keeps original benchmark path
}

type LocalFamilyMetrics struct {
    AdmittedBatches,AdmittedRecords int64
    CommittedBatches,CommittedRecords int64
    ReplayedBatches,ReplayedRecords int64
    EvidenceRows,CopyCalls int64
    PeakQueued int
    BulkGroups,BulkSQLUnits,PeakGroupRecords int64
    BlockedAdmissions int64
    BlockedAdmissionTime time.Duration
    InspectTime,CopyTime,CommitTime time.Duration
    MetadataTime,CompletionTime,TransactionTime time.Duration
    CopyBytes int64
    CopyTables map[string]localBulkTableMetrics
}
type LocalPoolMetrics struct {
    WorkersOpened,PeakWorkers,WorkersRetired int
    Families map[string]LocalFamilyMetrics
    Elapsed time.Duration
    PeakBlockedAdmissions int64
    BulkPeakRecords,BulkPeakSourceBytes,BulkPeakProjectedBytes int64
}

var localFamilyNames=[4]string{"observations","conntrack","identity","health"}

func localFamilyIndex(stream string)int{
    for i,name:=range localFamilyNames{if name==stream{return i}}
    return -1
}

func(o LocalPoolOptions)validate()error{
    if o.MinWorkers<1||o.MaxWorkers<o.MinWorkers||o.MaxWorkers>32||
       o.QueuePerFamily<1||o.QueuePerFamily>16||o.PreparationWorkers<0||o.PreparationWorkers>32 || o.BulkGroupRecords<0 || o.BulkGroupRecords>localBulkTargetRecords {
        return errors.New("C1 local pool: workers 1..32, queue slots per family 1..16")
    }
    return nil
}

type localPool struct{
    ctx context.Context
    cancel context.CancelFunc
    factory LocalWorkerFactory
    options LocalPoolOptions
    mu sync.Mutex
    queues [4]chan sensorsor.BatchSQL
    failure error
    metrics LocalPoolMetrics
    blocked,peakBlocked atomic.Int64
}

// RunLocalPool owns the entire producer/worker lifetime. A producer may call
// emit from several goroutines, but MUST join them before returning. Ownership
// of a submitted plan transfers to the pool: do not mutate it after admission.
// Every queue slot is one already bounded original batch. All four families
// share the same worker ceiling; no per-family worker multiplication.
// Success means SQL drained, NOT independent verifier-B acceptance.
func RunLocalPool(parent context.Context,o LocalPoolOptions,factory LocalWorkerFactory,
    source LocalPlanSource)(LocalPoolMetrics,error){
    if source==nil{return LocalPoolMetrics{},errors.New("C1 local pool: missing source")}
    return runLocalPool(parent,o,factory,func(ctx context.Context,emit func(sensorsor.BatchSQL)error,_ func()int)error{return source(ctx,emit)})
}

// The local source may observe actual downstream queue pressure without
// changing the public callback contract or any queue capacity.
func runLocalPool(parent context.Context,o LocalPoolOptions,factory LocalWorkerFactory,
    source func(context.Context,func(sensorsor.BatchSQL)error,func()int)error)(LocalPoolMetrics,error){
    if parent==nil||factory==nil||source==nil{return LocalPoolMetrics{},errors.New("C1 local pool: incomplete configuration")}
    if err:=o.validate();err!=nil{return LocalPoolMetrics{},err}
    ctx,cancel:=context.WithCancel(parent)
    defer cancel()
    started:=time.Now()
    p:=&localPool{ctx:ctx,cancel:cancel,factory:factory,options:o,
        metrics:LocalPoolMetrics{Families:map[string]LocalFamilyMetrics{}}}
    for i,name:=range localFamilyNames{
        p.queues[i]=make(chan sensorsor.BatchSQL,o.QueuePerFamily)
        p.metrics.Families[name]=LocalFamilyMetrics{}
    }
    group:=newLocalAdaptiveGroup(ctx,o.MinWorkers,o.MaxWorkers,func()int{
        n:=int(p.blocked.Load());for _,q:=range p.queues{n+=len(q)};return n
    },p.runWorker)

    err:=source(ctx,p.admit,func()int{return int(p.blocked.Load())})
    if err!=nil{p.fail(err)}
    // Source has joined its producers: only now may queues close.
    for _,q:=range p.queues{close(q)}
    stats:=group.drain()
    p.metrics.PeakWorkers=stats.Peak
    p.metrics.WorkersRetired=stats.Retired
    p.metrics.PeakBlockedAdmissions=p.peakBlocked.Load()
    p.mu.Lock()
    defer p.mu.Unlock()
    p.metrics.Elapsed=time.Since(started)
    if p.failure!=nil{return p.metrics,p.failure}
    if err:=parent.Err();err!=nil{return p.metrics,err}
    for name,m:=range p.metrics.Families{
        if m.AdmittedBatches!=m.CommittedBatches+m.ReplayedBatches||
           m.AdmittedRecords!=m.CommittedRecords+m.ReplayedRecords{
            return p.metrics,fmt.Errorf("C1 local pool: undrained family %s",name)
        }
    }
    return p.metrics,nil
}

func(p *localPool)fail(err error){
    if err==nil{return}
    p.mu.Lock()
    if p.failure==nil{p.failure=err;p.cancel()}
    p.mu.Unlock()
}

func(p *localPool)admit(b sensorsor.BatchSQL)error{
    if err:=p.ctx.Err();err!=nil{return err}
    if err:=b.Validate();err!=nil{return err}
    i:=localFamilyIndex(b.Stream)
    if i<0{return fmt.Errorf("C1 local pool: unknown family %s",b.Stream)}
    // Reject invalid payload sizes before they consume queue credits.
    if b.Bytes>FrozenChunkBytes||b.Evidence.Count>FrozenChunkRecords{
        return errors.New("C1 local pool: batch exceeds approved frozen bounds")
    }
    var waited time.Duration
    blocked:=false
    select{
    case <-p.ctx.Done():return p.ctx.Err()
    case p.queues[i]<-b:
    default:
        blocked=true
        began:=time.Now()
        n:=p.blocked.Add(1)
        for old:=p.peakBlocked.Load();n>old;old=p.peakBlocked.Load(){if p.peakBlocked.CompareAndSwap(old,n){break}}
        select{
        case <-p.ctx.Done():p.blocked.Add(-1);return p.ctx.Err()
        case p.queues[i]<-b:
        }
        p.blocked.Add(-1)
        waited=time.Since(began)
    }
    p.mu.Lock()
    m:=p.metrics.Families[b.Stream]
    if blocked{m.BlockedAdmissions++;m.BlockedAdmissionTime+=waited}
    m.AdmittedBatches++
    m.AdmittedRecords+=int64(b.Evidence.Count)
    if depth:=len(p.queues[i]);depth>m.PeakQueued{m.PeakQueued=depth}
    p.metrics.Families[b.Stream]=m
    p.mu.Unlock()
    return nil
}

func(p *localPool)runWorker(retire <-chan struct{},setBusy func(bool)){
    worker,err:=p.factory(p.ctx)
    if err!=nil{p.fail(fmt.Errorf("C1 local pool: open SQL worker: %w",err));return}
    if worker==nil{p.fail(errors.New("C1 local pool: nil SQL worker"));return}
    p.mu.Lock()
    p.metrics.WorkersOpened++
    p.mu.Unlock()
    defer func(){
        ctx,cancel:=context.WithTimeout(context.Background(),10*time.Second)
        defer cancel()
        if err:=worker.Close(ctx);err!=nil{p.fail(fmt.Errorf("C1 local pool: close SQL worker: %w",err))}
    }()
    // Each worker disables locally observed closed channels so a drained
    // family cannot spin or prevent another family from completing.
    q:=p.queues
    for q[0]!=nil||q[1]!=nil||q[2]!=nil||q[3]!=nil{
        if p.ctx.Err()!=nil||localRetired(retire){return}
        var b sensorsor.BatchSQL
        var ok bool
        var i int
        select{
        case <-p.ctx.Done():return
        case <-retire:return
        case b,ok=<-q[0]:i=0
        case b,ok=<-q[1]:i=1
        case b,ok=<-q[2]:i=2
        case b,ok=<-q[3]:i=3
        }
        if !ok{q[i]=nil;continue}
        if p.ctx.Err()!=nil{return}
        setBusy(true)
        result,err:=worker.Commit(p.ctx,b)
        setBusy(false)
        p.mu.Lock()
        if err==nil && result.SourceRows!=int64(b.Evidence.Count){
            err=errors.New("C1 local pool: SQL worker source count mismatch")
        }
        if err==nil{
            m:=p.metrics.Families[b.Stream]
            if result.AlreadyCommitted{
                m.ReplayedBatches++
                m.ReplayedRecords+=result.SourceRows
            }else{
                m.CommittedBatches++
                m.CommittedRecords+=result.SourceRows
            }
            m.EvidenceRows+=result.EvidenceRows
            m.CopyCalls+=result.CopyCalls
            m.InspectTime+=result.InspectTime
            m.CopyTime+=result.CopyTime
            m.CommitTime+=result.CommitTime
            p.metrics.Families[b.Stream]=m
        }
        p.mu.Unlock()
        if err!=nil{p.fail(fmt.Errorf("C1 local pool: batch %s: %w",b.BatchUUID,err));return}
    }
}

// RunLocalFrozenWriter connects the single-pass roster reader directly to
// the native SQL dispatcher. No source cache or IPC process is involved.
func RunLocalFrozenWriter(ctx context.Context,root string,roster LocalFrozenRoster,
    manifest,socket,role,authorization string,readerWorkers int,o LocalPoolOptions)(FrozenSummary,LocalPoolMetrics,error){
    var summary FrozenSummary
    if authorization!=CloneWriteAuthorization||readerWorkers<1||readerWorkers>32{
        return summary,LocalPoolMetrics{},errors.New("C1 local writer: explicit clone authorization required")
    }
    source:=func(c context.Context,emit func(sensorsor.BatchSQL)error,blocked func()int)error{
        var e error
        summary,e=streamLocalFrozenParallel(c,root,roster,manifest,readerWorkers,o.PreparationWorkers,true,emit,blocked)
        return e
    }
    if o.BulkGroupRecords>0{
        limits:=defaultLocalBulkLimits()
        limits.Records=o.BulkGroupRecords
        metrics,err:=runLocalBulkPool(ctx,o,limits,func(c context.Context)(localBulkCommitter,error){
            return OpenLocalPGWriter(c,socket,role,authorization)
        },source)
        return summary,metrics,err
    }
    metrics,err:=runLocalPool(ctx,o,func(c context.Context)(LocalCommitWorker,error){
        return OpenLocalPGWriter(c,socket,role,authorization)
    },source)
    return summary,metrics,err
}
