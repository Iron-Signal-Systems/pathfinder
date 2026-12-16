// Finite development processing retained exclusively for regression coverage.
package sensorc1

// The bulk dispatcher owns one global evidence budget. Open groups,
// runnable SQL units and executing units all consume the same credits.
// Readers/preparers do not create additional SQL pools per segment.
import (
    "context"
    "errors"
    "fmt"
    "sync"
    "sync/atomic"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
)

const (
    localBulkBudgetRecords = 1000000
    localBulkBudgetSourceBytes = 4 << 30
    localBulkBudgetProjectedBytes = 4 << 30
    localBulkSQLUnitRecords = localBulkTargetRecords
    localBulkSQLUnitProjectedBytes = localBulkMaxProjectedBytes
)

type localBulkBudget struct{ records,source,projected int }
func(b localBulkBudget)fits(m localBulkMeasured)bool{
    return m.plan.Evidence.Count<=localBulkBudgetRecords-b.records&&
        m.plan.Bytes<=localBulkBudgetSourceBytes-b.source&&
        m.bytes<=localBulkBudgetProjectedBytes-b.projected
}
func(b *localBulkBudget)add(m localBulkMeasured){
    b.records+=m.plan.Evidence.Count;b.source+=m.plan.Bytes;b.projected+=m.bytes
}
func(b *localBulkBudget)release(g *localBulkGroup){
    b.records-=g.records;b.source-=g.sourceBytes;b.projected-=g.projectedBytes
}

type localBulkCommitter interface{
    commitBulkGroup(context.Context,*localBulkGroup)(localBulkCommitResult,error)
    Close(context.Context)error
}
type localBulkFactory func(context.Context)(localBulkCommitter,error)

type localBulkDispatcher struct{
    ctx context.Context
    cancel context.CancelFunc
    factory localBulkFactory
    limits localBulkLimits
    sourceCredits *localSourceCredits
    input chan localBulkMeasured
    ready chan *localBulkGroup
    completed chan *localBulkGroup
    runnable atomic.Int64
    eligible atomic.Int64
    finishedRecords,finishedUnits atomic.Int64
    activeWorkers atomic.Int64
    pressure atomic.Bool
    blocked,peakBlocked atomic.Int64
    mu sync.Mutex
    failure error
    metrics LocalPoolMetrics
}

func(p *localBulkDispatcher)fail(err error){
    if err==nil{return}
    p.mu.Lock()
    if p.failure==nil{p.failure=err;p.cancel()}
    p.mu.Unlock()
}

func(p *localBulkDispatcher)admit(b sensorsor.BatchSQL)error{
    if err:=p.ctx.Err();err!=nil{return err}
    if err:=b.Validate();err!=nil{return err}
    if localFamilyIndex(b.Stream)<0||b.Bytes>FrozenChunkBytes||b.Evidence.Count>FrozenChunkRecords{
        return errors.New("C1 bulk: original outside frozen source contract")
    }
    m,err:=measureLocalBulkPlanMode(b,p.limits.ProjectedBytes,true);if err!=nil{return err}
    if b.Evidence.Count>p.limits.Records||b.Bytes>p.limits.SourceBytes{
        return errors.New("C1 bulk: original outside group bounds")
    }
    waited:=time.Duration(0)
    blocked:=false
    select{
    case <-p.ctx.Done():return p.ctx.Err()
    case p.input<-m:
    default:
        began:=time.Now();blocked=true
        n:=p.blocked.Add(1)
        for old:=p.peakBlocked.Load();n>old;old=p.peakBlocked.Load(){if p.peakBlocked.CompareAndSwap(old,n){break}}
        select{
        case <-p.ctx.Done():p.blocked.Add(-1);return p.ctx.Err()
        case p.input<-m:
        }
        p.blocked.Add(-1);waited=time.Since(began)
    }
    p.mu.Lock()
    f:=p.metrics.Families[b.Stream]
    f.AdmittedBatches++;f.AdmittedRecords+=int64(b.Evidence.Count)
    if blocked{f.BlockedAdmissions++;f.BlockedAdmissionTime+=waited}
    p.metrics.Families[b.Stream]=f
    p.mu.Unlock()
    return nil
}

// A released group is already a bounded SQL transaction unit. Do not
// subdivide it into arbitrary 25K pieces or allocate duplicate plan lists.
func splitLocalBulkGroup(g *localBulkGroup)[]*localBulkGroup{
    return []*localBulkGroup{g}
}

func(p *localBulkDispatcher)dispatch()error{
    defer close(p.ready)
    tick:=time.NewTicker(25*time.Millisecond);defer tick.Stop()
    open:=make(map[string]*localBulkGroup)
    var queues [4][]*localBulkGroup
    var budget localBulkBudget
    nextFamily:=0
    executing:=0
    targetRecords:=[4]int{10000,10000,10000,10000} // startup estimates, not ceilings
    for i:=range targetRecords{targetRecords[i]=min(targetRecords[i],p.limits.Records)}
    // First registration is transactional. Until its first successful
    // commit, do not occupy several SQL connections waiting on the same
    // segment's unique-index conflict. Other segments remain eligible.
    registering:=map[string]bool{}
    registered:=map[string]bool{}
    const targetServiceTime=time.Second
    const idleReleaseAge=250*time.Millisecond
    // Count unique unregistered segments at most once, because only
    // their first unit is eligible until registration commits.
    eligibleCount:=func()int{
        n:=0
        seen:=map[string]bool{}
        for _,q:=range queues{for _,g:=range q{
            key:=g.plans[0].SegmentUUID
            if !registered[key]{if registering[key]||seen[key]{continue};seen[key]=true}
            n++
        }}
        return n
    }
    input:=p.input
    var pending *localBulkMeasured
    flush:=func(key string,g *localBulkGroup){
        delete(open,key)
        units:=splitLocalBulkGroup(g)
        i:=localFamilyIndex(g.plans[0].Stream)
        queues[i]=append(queues[i],units...)
        p.runnable.Add(int64(len(units)))
        p.mu.Lock()
        f:=p.metrics.Families[g.plans[0].Stream]
        f.BulkGroups++;f.BulkSQLUnits+=int64(len(units))
        if len(queues[i])>f.PeakQueued{f.PeakQueued=len(queues[i])}
        if int64(g.records)>f.PeakGroupRecords{f.PeakGroupRecords=int64(g.records)}
        p.metrics.Families[g.plans[0].Stream]=f
        p.mu.Unlock()
    }
    for{
        if err:=p.ctx.Err();err!=nil{return err}
        now:=time.Now()
        for key,g:=range open{if g.due(now)||input==nil{flush(key,g)}}
        // Keep the next available SQL slot supplied; only accumulate
        // large units when existing workers already have sufficient work.
        // The soft target follows measured transaction service time.
        active:=max(1,int(p.activeWorkers.Load()))
        readyCount:=0
        for key,g:=range open{
            if g.records>=targetRecords[localFamilyIndex(g.plans[0].Stream)] {
                flush(key,g)
            }
        }
        readyCount=eligibleCount()
        free:=active-executing-readyCount
        for free>0{
            var key string
            var oldest *localBulkGroup
            for k,g:=range open{
                if !registered[k]&&registering[k]{continue}
                if now.Sub(g.first)>=idleReleaseAge && (oldest==nil||g.first.Before(oldest.first)){key,oldest=k,g}
            }
            if oldest==nil{break}
            flush(key,oldest)
            // A queued first registration may already exist for this
            // segment; recompute rather than treating it as new capacity.
            free=active-executing-eligibleCount()
        }
        if pending!=nil{
            if budget.fits(*pending){
                key:=pending.plan.SegmentUUID
                g:=open[key]
                if g==nil{g,_=newLocalBulkGroup(p.limits);open[key]=g}
                ok,err:=g.tryAddMeasured(*pending,now);if err!=nil{return err}
                if !ok{
                    flush(key,g)
                    g,_=newLocalBulkGroup(p.limits);open[key]=g
                    ok,err=g.tryAddMeasured(*pending,now)
                    if err!=nil{return err};if !ok{return errors.New("C1 bulk: original cannot fit empty group")}
                }
                budget.add(*pending)
                p.mu.Lock()
                if int64(budget.records)>p.metrics.BulkPeakRecords{p.metrics.BulkPeakRecords=int64(budget.records)}
                if int64(budget.source)>p.metrics.BulkPeakSourceBytes{p.metrics.BulkPeakSourceBytes=int64(budget.source)}
                if int64(budget.projected)>p.metrics.BulkPeakProjectedBytes{p.metrics.BulkPeakProjectedBytes=int64(budget.projected)}
                p.mu.Unlock()
                pending=nil;p.pressure.Store(false)
                if g.due(now)||input==nil{flush(key,g)}
            }else{
                // Credits may be held by unsealed groups. Publish them
                // before waiting; otherwise memory pressure can deadlock.
                p.pressure.Store(true)
                if p.runnable.Load()==0 {
                    var key string
                    var oldest *localBulkGroup
                    for k,g:=range open{if oldest==nil||g.first.Before(oldest.first){key,oldest=k,g}}
                    if oldest!=nil{flush(key,oldest)}
                }
            }
        }
        // Only count genuinely runnable groups. Waiting on the first
        // segment registration is not demand for more SQL connections.
        p.eligible.Store(int64(eligibleCount()))
        var out chan *localBulkGroup
        var unit *localBulkGroup
        family,position:=-1,-1
        for n:=0;n<len(queues);n++{
            i:=(nextFamily+n)%len(queues)
            for j,g:=range queues[i]{
                key:=g.plans[0].SegmentUUID
                if !registered[key]&&registering[key]{continue}
                out=p.ready;unit=g;family=i;position=j;break
            }
            if unit!=nil{break}
        }
        if input==nil&&pending==nil&&len(open)==0&&unit==nil&&budget.records==0{
            if budget.source!=0||budget.projected!=0{return errors.New("C1 bulk: outstanding credit mismatch")}
            return nil
        }
        receive:=input
        if pending!=nil{receive=nil}
        select{
        case <-p.ctx.Done():return p.ctx.Err()
        case <-tick.C:
        case m,ok:=<-receive:
            if !ok{input=nil}else{pending=&m}
        case out<-unit:
            key:=unit.plans[0].SegmentUUID
            if !registered[key]{registering[key]=true}
            q:=queues[family]
            copy(q[position:],q[position+1:]);q[len(q)-1]=nil;queues[family]=q[:len(q)-1]
            nextFamily=(family+1)%len(queues)
            p.runnable.Add(-1);executing++
        case done:=<-p.completed:
            executing--
            key:=done.plans[0].SegmentUUID
            delete(registering,key);registered[key]=true
            if executing<0{return errors.New("C1 bulk: negative executing count")}
            if done.serviceTime>0 {
                // EWMA of records sustainable in one second of actual
                // worker service. Clamp to original and configured limits.
                estimate:=float64(done.records)*float64(targetServiceTime)/float64(done.serviceTime)
                estimate=max(float64(min(FrozenChunkRecords,p.limits.Records)),min(float64(p.limits.Records),estimate))
                familyIndex:=localFamilyIndex(done.plans[0].Stream)
                next:=int(0.75*float64(targetRecords[familyIndex])+0.25*estimate)
                targetRecords[familyIndex]=max(min(FrozenChunkRecords,p.limits.Records),min(p.limits.Records,next))
            }
            budget.release(done)
            if p.sourceCredits!=nil{if err:=p.sourceCredits.release(done.records,done.sourceBytes);err!=nil{return err}}
            if budget.records<0||budget.source<0||budget.projected<0{return errors.New("C1 bulk: negative credit ledger")}
        }
    }
}

func(p *localBulkDispatcher)worker(retire <-chan struct{},busy func(bool)){
    w,err:=p.factory(p.ctx);if err!=nil{p.fail(err);return}
    if w==nil{p.fail(errors.New("C1 bulk: nil worker"));return}
    p.mu.Lock();p.metrics.WorkersOpened++;p.mu.Unlock()
    defer func(){
        ctx,cancel:=context.WithTimeout(context.Background(),10*time.Second);defer cancel()
        if err:=w.Close(ctx);err!=nil{p.fail(err)}
    }()
    for{
        if p.ctx.Err()!=nil||localRetired(retire){return}
        select{
        case <-p.ctx.Done():return
        case <-retire:return
        case g,ok:=<-p.ready:
            if !ok{return}
            busy(true)
            began:=time.Now()
            result,err:=w.commitBulkGroup(p.ctx,g)
            g.serviceTime=time.Since(began)
            if err==nil&&(result.NewRecords+result.ReplayedRecords!=int64(g.records)||
                result.NewBatches+result.ReplayedBatches!=int64(len(g.plans))){
                err=errors.New("C1 bulk: SQL unit reconciliation mismatch")
            }
            if err!=nil{p.fail(err);return}
            p.mu.Lock()
            f:=p.metrics.Families[g.plans[0].Stream]
            f.CommittedBatches+=result.NewBatches;f.ReplayedBatches+=result.ReplayedBatches
            f.CommittedRecords+=result.NewRecords;f.ReplayedRecords+=result.ReplayedRecords
            f.EvidenceRows+=result.EvidenceRows;f.CopyCalls+=result.CopyCalls
            f.InspectTime+=result.InspectTime;f.CopyTime+=result.CopyTime;f.CommitTime+=result.CommitTime
            f.MetadataTime+=result.MetadataTime;f.CompletionTime+=result.CompletionTime;f.TransactionTime+=result.TransactionTime;f.CopyBytes+=result.CopyBytes
            if f.CopyTables==nil{f.CopyTables=make(map[string]localBulkTableMetrics)}
            for name,m:=range result.CopyTables{v:=f.CopyTables[name];v.Rows+=m.Rows;v.Calls+=m.Calls;v.Bytes+=m.Bytes;v.Time+=m.Time;f.CopyTables[name]=v}
            p.metrics.Families[g.plans[0].Stream]=f
            p.mu.Unlock()
            p.finishedRecords.Add(result.NewRecords+result.ReplayedRecords)
            p.finishedUnits.Add(1)
            select{case <-p.ctx.Done():return;case p.completed<-g:}
            busy(false)
        }
    }
}

func runLocalBulkPool(parent context.Context,o LocalPoolOptions,limits localBulkLimits,factory localBulkFactory,
    source func(context.Context,func(sensorsor.BatchSQL)error,func()int)error)(LocalPoolMetrics,error){
    return runLocalBulkPoolWithCredits(parent,o,limits,factory,source,nil)
}

func runLocalBulkPoolWithCredits(parent context.Context,o LocalPoolOptions,limits localBulkLimits,factory localBulkFactory,
    source func(context.Context,func(sensorsor.BatchSQL)error,func()int)error,credits *localSourceCredits)(LocalPoolMetrics,error){
    if parent==nil||factory==nil||source==nil{return LocalPoolMetrics{},errors.New("C1 bulk: incomplete configuration")}
    if err:=o.validate();err!=nil{return LocalPoolMetrics{},err}
    if err:=limits.validate();err!=nil{return LocalPoolMetrics{},err}
    ctx,cancel:=context.WithCancel(parent);defer cancel()
    start:=time.Now()
    p:=&localBulkDispatcher{ctx:ctx,cancel:cancel,factory:factory,limits:limits,sourceCredits:credits,
        input:make(chan localBulkMeasured),ready:make(chan *localBulkGroup),completed:make(chan *localBulkGroup,o.MaxWorkers),
        metrics:LocalPoolMetrics{Families:map[string]LocalFamilyMetrics{}}}
    for _,name:=range localFamilyNames{p.metrics.Families[name]=LocalFamilyMetrics{}}
    p.activeWorkers.Store(int64(o.MinWorkers))
    var feedback localBulkSQLFeedback
    workers:=newLocalAdaptiveGroupWithFeedback(ctx,o.MinWorkers,o.MaxWorkers,func()int{return int(p.eligible.Load())},p.worker,localHostCPU,
        func(now time.Time,workers,busy,pending int,headroom bool)(bool,bool){p.activeWorkers.Store(int64(workers));return feedback.observeWithHeadroom(now,workers,busy,pending,p.finishedRecords.Load(),p.finishedUnits.Load(),headroom)})
    done:=make(chan struct{})
    go func(){defer close(done);if err:=p.dispatch();err!=nil{p.fail(err)}}()
    if err:=source(ctx,p.admit,func()int{if p.pressure.Load()||p.blocked.Load()>0||p.eligible.Load()>=max(int64(1),p.activeWorkers.Load()){return 1};return 0});err!=nil{p.fail(err)}
    close(p.input);<-done
    stats:=workers.drain()
    p.mu.Lock();defer p.mu.Unlock()
    p.metrics.PeakWorkers=stats.Peak;p.metrics.WorkersRetired=stats.Retired;p.metrics.PeakBlockedAdmissions=p.peakBlocked.Load()
    p.metrics.Elapsed=time.Since(start)
    if p.failure!=nil{return p.metrics,p.failure}
    if err:=parent.Err();err!=nil{return p.metrics,err}
    if credits!=nil{
        records,bytes,peakRecords,peakBytes:=credits.snapshot()
        if records!=0||bytes!=0{return p.metrics,errors.New("C1 bulk: undrained preparation-to-commit credits")}
        p.metrics.BulkPeakRecords=int64(peakRecords);p.metrics.BulkPeakSourceBytes=int64(peakBytes)
    }
    for name,f:=range p.metrics.Families{
        if f.AdmittedBatches!=f.CommittedBatches+f.ReplayedBatches||f.AdmittedRecords!=f.CommittedRecords+f.ReplayedRecords{
            return p.metrics,fmt.Errorf("C1 bulk: undrained family %s",name)
        }
    }
    return p.metrics,nil
}
