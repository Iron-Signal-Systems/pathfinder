// Finite development processing retained exclusively for regression coverage.
package sensorc1

// READY A assigns only original identities. A worker owns preparation,
// normalization, grouping, its persistent connection and durable commit.
// Neither prepared plans nor projected row buffers cross worker boundaries.
import (
    "context"
    "errors"
    "fmt"
    "os"
    "path/filepath"
    "sync"
    "sync/atomic"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
)

type unifiedReadyLane struct {
    segment *localReadySegment
    queue []receiverReadyOriginal
    queuedRecords int
    firstReady time.Time
    registering, registered bool
}
type unifiedReadyJob struct {
    lane *unifiedReadyLane
    originals []receiverReadyOriginal
    records, bytes int
}
type unifiedReadyA struct {
    ctx context.Context
    cancel context.CancelFunc
    limits localBulkLimits
    mu sync.Mutex
    changed chan struct{}
    lanes [4][]*unifiedReadyLane
    bySegment map[string]*unifiedReadyLane
    nextFamily int
    nextLane [4]int
    target [4]int
    closed bool
    queued, records, source, projected int
    failure error
    summary FrozenSummary
    metrics LocalPoolMetrics
    finishedRecords, finishedUnits atomic.Int64
}

func newUnifiedReadyA(ctx context.Context,cancel context.CancelFunc,limits localBulkLimits,summary FrozenSummary)*unifiedReadyA{
    a:=&unifiedReadyA{ctx:ctx,cancel:cancel,limits:limits,changed:make(chan struct{}),bySegment:make(map[string]*unifiedReadyLane),summary:summary,metrics:LocalPoolMetrics{Families:make(map[string]LocalFamilyMetrics)}}
    for i,name:=range localFamilyNames{a.target[i]=min(10000,limits.Records);a.metrics.Families[name]=LocalFamilyMetrics{}}
    return a
}
func(a *unifiedReadyA)signalLocked(){close(a.changed);a.changed=make(chan struct{})}
func(a *unifiedReadyA)fail(e error){
    if e==nil{return}
    a.mu.Lock();defer a.mu.Unlock()
    if a.failure==nil{a.failure=e;a.cancel();a.signalLocked()}
}
func(a *unifiedReadyA)publish(j receiverReadyOriginal)error{
    i:=localFamilyIndex(string(j.segment.stream))
    if i<0||j.batch.Records<1||j.batch.Records>min(FrozenChunkRecords,a.limits.Records)||
       j.batch.Bytes<1||j.batch.Bytes>min(FrozenChunkBytes,a.limits.SourceBytes){return errors.New("C1 unified A: original outside bounds")}
    a.mu.Lock();defer a.mu.Unlock()
    if a.closed{return errors.New("C1 unified A: publication after source closed")}
    l:=a.bySegment[j.segment.id]
    if l==nil{l=&unifiedReadyLane{segment:j.segment};a.bySegment[j.segment.id]=l;a.lanes[i]=append(a.lanes[i],l)}
    if len(l.queue)==0{l.firstReady=time.Now()}
    l.queue=append(l.queue,j);l.queuedRecords+=j.batch.Records;a.queued++
    a.summary.LocalPeakRawQueue=max(a.summary.LocalPeakRawQueue,a.queued)
    f:=a.metrics.Families[string(j.segment.stream)]
    f.PeakQueued=max(f.PeakQueued,len(l.queue));a.metrics.Families[string(j.segment.stream)]=f
    a.signalLocked()
    return nil
}
func(a *unifiedReadyA)closeSource(){a.mu.Lock();defer a.mu.Unlock();a.closed=true;a.signalLocked()}

// Called only with a.mu held. A first-registration job fences its own
// segment, not other segments/families. Later disjoint jobs may overlap.
const unifiedReadyPartialAge=250*time.Millisecond

func(a *unifiedReadyA)laneEligible(l *unifiedReadyLane,i int,now time.Time)bool{
    return len(l.queue)>0&&!l.registering&&(a.closed||l.queuedRecords>=a.target[i]||now.Sub(l.firstReady)>=unifiedReadyPartialAge)
}
func(a *unifiedReadyA)takeLocked()*unifiedReadyJob{
    now:=time.Now()
    for n:=0;n<len(a.lanes);n++{
        i:=(a.nextFamily+n)%len(a.lanes)
        lanes:=a.lanes[i]
        for k:=0;k<len(lanes);k++{
            pos:=(a.nextLane[i]+k)%len(lanes);l:=lanes[pos]
            if !a.laneEligible(l,i,now){continue}
            j:=&unifiedReadyJob{lane:l}
            for _,o:=range l.queue{
                if len(j.originals)>=a.limits.Originals||
                   o.batch.Records>min(a.limits.Records-j.records,localBulkBudgetRecords-a.records-j.records)||
                   o.batch.Bytes>min(a.limits.SourceBytes-j.bytes,localBulkBudgetSourceBytes-a.source-j.bytes){break}
                j.originals=append(j.originals,o);j.records+=o.batch.Records;j.bytes+=o.batch.Bytes
                if j.records>=a.target[i]{break}
            }
            if len(j.originals)==0{continue}
            for x:=range j.originals{l.queue[x]=receiverReadyOriginal{}}
            l.queue=l.queue[len(j.originals):];l.queuedRecords-=j.records
            if len(l.queue)==0{l.firstReady=time.Time{}}
            a.queued-=len(j.originals);a.records+=j.records;a.source+=j.bytes
            if !l.registered{l.registering=true}
            a.nextFamily=(i+1)%len(a.lanes);a.nextLane[i]=(pos+1)%len(lanes)
            a.metrics.BulkPeakRecords=max(a.metrics.BulkPeakRecords,int64(a.records))
            a.metrics.BulkPeakSourceBytes=max(a.metrics.BulkPeakSourceBytes,int64(a.source))
            return j
        }
    }
    return nil
}
func(a *unifiedReadyA)pending()int{
    a.mu.Lock();defer a.mu.Unlock()
    if a.records>=localBulkBudgetRecords||a.source>=localBulkBudgetSourceBytes{return 0}
    n:=0;now:=time.Now()
    for i,lanes:=range a.lanes{
        for _,l:=range lanes{
            if !a.laneEligible(l,i,now){continue}
            first:=l.queue[0].batch
            if first.Records>localBulkBudgetRecords-a.records||first.Bytes>localBulkBudgetSourceBytes-a.source{continue}
            // Count only eligible identity groups; no projected work exists.
            if !l.registered{n++;continue}
            // Estimate using first-original size; this is a scaling hint.
            per:=max(1,a.target[i]/first.Records)
            n+=(len(l.queue)+per-1)/per
        }
    }
    return n
}
func(a *unifiedReadyA)take(retire <-chan struct{})(*unifiedReadyJob,error){
    for{
        if err:=a.ctx.Err();err!=nil{return nil,err}
        if localRetired(retire){return nil,nil}
        a.mu.Lock()
        j:=a.takeLocked()
        done:=a.closed&&a.queued==0
        changed:=a.changed
        a.mu.Unlock()
        if j!=nil{return j,nil}
        if done{return nil,nil}
        timer:=time.NewTimer(100*time.Millisecond)
        select{case <-a.ctx.Done():timer.Stop();return nil,a.ctx.Err();case <-retire:timer.Stop();return nil,nil;case <-changed:timer.Stop();case <-timer.C:}
    }
}
func(a *unifiedReadyA)finish(j *unifiedReadyJob,success bool,elapsed time.Duration){
    a.mu.Lock();defer a.mu.Unlock()
    a.records-=j.records;a.source-=j.bytes
    if success{
        j.lane.registering=false;j.lane.registered=true
        i:=localFamilyIndex(string(j.lane.segment.stream))
        if elapsed>0{
            estimate:=float64(j.records)/elapsed.Seconds()
            estimate=max(float64(min(FrozenChunkRecords,a.limits.Records)),min(float64(a.limits.Records),estimate))
            a.target[i]=max(1,min(a.limits.Records,int(.75*float64(a.target[i])+.25*estimate)))
        }
    }
    a.signalLocked()
}
func(a *unifiedReadyA)tryProjected(n int)(bool,<-chan struct{}){
    a.mu.Lock();defer a.mu.Unlock()
    if n>0&&n<=localBulkBudgetProjectedBytes-a.projected{
        a.projected+=n
        a.metrics.BulkPeakProjectedBytes=max(a.metrics.BulkPeakProjectedBytes,int64(a.projected))
        return true,nil
    }
    return false,a.changed
}
func(a *unifiedReadyA)releaseProjected(n int){
    a.mu.Lock();defer a.mu.Unlock()
    a.projected-=n;a.signalLocked()
}

// At most one currently measured original per worker is outside the
// admitted projected-byte ledger, as in the previous preparation path.
// Never wait for projected credits while retaining a nonempty group:
// commit that group first, so competing workers cannot deadlock.
func(a *unifiedReadyA)process(w localBulkCommitter,j *unifiedReadyJob,prepare func(receiverReadyOriginal)(sensorsor.BatchSQL,error))(err error){
    began:=time.Now()
    defer func(){a.finish(j,err==nil,time.Since(began))}()
    g,_:=newLocalBulkGroup(a.limits)
    held:=0
    defer func(){if held>0{a.releaseProjected(held)}}()
    commit:=func()error{
        if len(g.plans)==0{return nil}
        result,e:=w.commitBulkGroup(a.ctx,g)
        if e!=nil{return e}
        if result.NewRecords+result.ReplayedRecords!=int64(g.records)||result.NewBatches+result.ReplayedBatches!=int64(len(g.plans)){return errors.New("C1 unified A: SQL unit reconciliation mismatch")}
        a.mu.Lock()
        f:=a.metrics.Families[g.plans[0].Stream]
        f.BulkGroups++;f.BulkSQLUnits++;f.PeakGroupRecords=max(f.PeakGroupRecords,int64(g.records))
        f.CommittedBatches+=result.NewBatches;f.ReplayedBatches+=result.ReplayedBatches
        f.CommittedRecords+=result.NewRecords;f.ReplayedRecords+=result.ReplayedRecords
        f.EvidenceRows+=result.EvidenceRows;f.CopyCalls+=result.CopyCalls
        f.InspectTime+=result.InspectTime;f.CopyTime+=result.CopyTime;f.CommitTime+=result.CommitTime
        f.MetadataTime+=result.MetadataTime;f.CompletionTime+=result.CompletionTime;f.TransactionTime+=result.TransactionTime;f.CopyBytes+=result.CopyBytes
        if f.CopyTables==nil{f.CopyTables=make(map[string]localBulkTableMetrics)}
        for name,m:=range result.CopyTables{v:=f.CopyTables[name];v.Rows+=m.Rows;v.Calls+=m.Calls;v.Bytes+=m.Bytes;v.Time+=m.Time;f.CopyTables[name]=v}
        a.metrics.Families[g.plans[0].Stream]=f
        a.mu.Unlock()
        a.finishedRecords.Add(result.NewRecords+result.ReplayedRecords);a.finishedUnits.Add(1)
        a.releaseProjected(g.projectedBytes);held-=g.projectedBytes
        g,_=newLocalBulkGroup(a.limits)
        return nil
    }
    for _,o:=range j.originals{
        if e:=a.ctx.Err();e!=nil{return e}
        at:=time.Now()
        plan,e:=prepare(o);if e!=nil{return fmt.Errorf("C1 unified A READY %s: %w",o.key,e)}
        if plan.BatchUUID!=o.batch.UUID||plan.SegmentUUID!=o.segment.id||plan.Bytes!=o.batch.Bytes||plan.Evidence==nil||plan.Evidence.Count!=o.batch.Records{return errors.New("C1 unified A: prepared original mismatch")}
        m,e:=measureLocalBulkPlanMode(plan,a.limits.ProjectedBytes,true);if e!=nil{return e}
        prep:=time.Since(at)
        // A pending measured original remains with this same worker.
        // Flush before an age/size boundary; do not re-project it.
        if g.due(time.Now())||m.bytes>a.limits.ProjectedBytes-g.projectedBytes||
           plan.Bytes>a.limits.SourceBytes-g.sourceBytes||plan.Evidence.Count>a.limits.Records-g.records||
           len(g.plans)>=a.limits.Originals{if e=commit();e!=nil{return e}}
        for{
            ok,changed:=a.tryProjected(m.bytes)
            if ok{held+=m.bytes;break}
            if len(g.plans)>0{if e=commit();e!=nil{return e};continue}
            select{case <-a.ctx.Done():return a.ctx.Err();case <-changed:}
        }
        ok,e:=g.tryAddMeasured(m,time.Now())
        if e!=nil{return e}
        if !ok{
            // Age can cross while waiting for credit. Retain the pending
            // original reservation, commit only the prior group, retry.
            if e=commit();e!=nil{return e}
            ok,e=g.tryAddMeasured(m,time.Now())
            if e!=nil{return e};if !ok{return errors.New("C1 unified A: original cannot fit empty group")}
        }
        a.mu.Lock()
        a.summary.Batches++;a.summary.Records+=int64(o.batch.Records);a.summary.ByStream[o.segment.stream]+=int64(o.batch.Records);a.summary.LocalPrepareTime+=prep
        f:=a.metrics.Families[plan.Stream];f.AdmittedBatches++;f.AdmittedRecords+=int64(o.batch.Records);a.metrics.Families[plan.Stream]=f
        a.mu.Unlock()
    }
    return commit()
}

func(a *unifiedReadyA)discover(dir string,originals []receiverReadyOriginal,maxWait time.Duration)error{
    pending:=make(map[string]receiverReadyOriginal,len(originals))
    for _,j:=range originals{pending[j.key]=j}
    last:=time.Now()
    var reconciled time.Time
    var offset int64
    send:=func(j receiverReadyOriginal)error{
        _,e:=os.Lstat(filepath.Join(dir,j.key+".ready.json"))
        if errors.Is(e,os.ErrNotExist){return nil};if e!=nil{return e}
        if e=a.publish(j);e!=nil{return e}
        delete(pending,j.key);last=time.Now()
        return nil
    }
    for len(pending)>0{
        if err:=a.ctx.Err();err!=nil{return err}
        keys,next,available:=receiverHintKeys(dir,offset);offset=next
        for _,key:=range keys{if j,ok:=pending[key];ok{if e:=send(j);e!=nil{return e}}}
        interval:=5*time.Second;if !available{interval=time.Second}
        if time.Since(reconciled)>=interval{
            for _,j:=range originals{if _,ok:=pending[j.key];ok{if e:=send(j);e!=nil{return e}}}
            reconciled=time.Now()
        }
        if len(pending)==0{break}
        if time.Since(last)>maxWait{return errors.New("C1 unified A: no published custody progress within deadline")}
        timer:=time.NewTimer(100*time.Millisecond)
        select{case <-a.ctx.Done():timer.Stop();return a.ctx.Err();case <-timer.C:}
    }
    return nil
}

func runUnifiedReceiverWriter(parent context.Context,dir string,r LocalFrozenRoster,manifest string,maxWait time.Duration,o LocalPoolOptions,factory localBulkFactory)(FrozenSummary,LocalPoolMetrics,error){
    var summary FrozenSummary
    if parent==nil||factory==nil||maxWait<=0||o.BulkGroupRecords<1{return summary,LocalPoolMetrics{},errors.New("C1 unified A: invalid options")}
    if err:=o.validate();err!=nil{return summary,LocalPoolMetrics{},err}
    limits:=defaultLocalBulkLimits();limits.Records=o.BulkGroupRecords
    summary,err:=validateLocalFrozenRoster(parent,dir,r,manifest);if err!=nil{return summary,LocalPoolMetrics{},err}
    originals,err:=receiverReadyOriginals(dir,r);if err!=nil{return summary,LocalPoolMetrics{},err}
    ctx,cancel:=context.WithCancel(parent);defer cancel()
    start:=time.Now()
    a:=newUnifiedReadyA(ctx,cancel,limits,summary)
    var feedback localBulkSQLFeedback
    workers:=newLocalAdaptiveGroupWithGrowthCPU(ctx,o.MinWorkers,o.MaxWorkers,a.pending,func(retire <-chan struct{},busy func(bool)){
        w,e:=factory(ctx);if e!=nil{a.fail(e);return}
        if w==nil{a.fail(errors.New("C1 unified A: nil SQL worker"));return}
        a.mu.Lock();a.metrics.WorkersOpened++;a.mu.Unlock()
        defer func(){c,stop:=context.WithTimeout(context.Background(),10*time.Second);defer stop();if e:=w.Close(c);e!=nil{a.fail(e)}}()
        for{
            j,e:=a.take(retire);if e!=nil{a.fail(e);return};if j==nil{return}
            busy(true)
            e=a.process(w,j,func(o receiverReadyOriginal)(sensorsor.BatchSQL,error){return prepareReceiverReady(r,o)})
            busy(false)
            if e!=nil{a.fail(e);return}
        }
    },localHostCPU,func(now time.Time,n,busy,pending int,headroom bool)(bool,bool){
        return feedback.observeWithHeadroom(now,n,busy,pending,a.finishedRecords.Load(),a.finishedUnits.Load(),headroom)
    },localUnifiedAGrowthCPU)
    if e:=a.discover(dir,originals,maxWait);e!=nil{a.fail(e)}
    a.closeSource()
    stats:=workers.drain()
    a.mu.Lock();defer a.mu.Unlock()
    a.metrics.PeakWorkers=stats.Peak;a.metrics.WorkersRetired=stats.Retired;a.metrics.Elapsed=time.Since(start)
    // Preparation is performed by the SQL workers, not a second pool.
    a.summary.LocalPreparationWorkers=0
    if a.failure!=nil{return a.summary,a.metrics,a.failure}
    if e:=parent.Err();e!=nil{return a.summary,a.metrics,e}
    if a.queued!=0||a.records!=0||a.source!=0||a.projected!=0||a.summary.Records!=r.Records||a.summary.Batches!=r.Batches{return a.summary,a.metrics,errors.New("C1 unified A: incomplete source or credits")}
    for name,f:=range a.metrics.Families{
        if f.AdmittedBatches!=f.CommittedBatches+f.ReplayedBatches||f.AdmittedRecords!=f.CommittedRecords+f.ReplayedRecords{return a.summary,a.metrics,fmt.Errorf("C1 unified A: undrained family %s",name)}
    }
    a.summary.Files=r.Files
    return a.summary,a.metrics,nil
}
