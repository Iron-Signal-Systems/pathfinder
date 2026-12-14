package sensorc1

// Local concurrency is a budget, not a throughput target. One controller
// is used by preparation, writer and independent B. Retirement is cooperative:
// workers finish their owned batch before closing a connection or returning.
import (
    "context"
    "fmt"
    "sync"
    "time"
)

type localAdaptiveStats struct { Started, Peak, Retired int }
type localAdaptiveGroup struct {
    ctx context.Context
    min,max int
    pending func() int
    run func(<-chan struct{},func(bool))
    sample func() localCPUSample
    growthCPU float64 // host CPU growth threshold
    retainedPhase int // -1 for existing independent callers; 0..3 for retained stages
    feedback func(time.Time,int,int,int,bool)(bool,bool) // optional SQL-only performance feedback
    mu sync.Mutex
    wg sync.WaitGroup
    active map[chan struct{}]*localAdaptiveWorker
    stats localAdaptiveStats
    stop,done chan struct{}
}
// Busy and retiring are guarded by the group mutex. Opening a connection
// counts as available capacity, not as another reason to grow the pool.
type localAdaptiveWorker struct{busy,retiring bool}
const (
    localAdaptiveIdleRetire = 30*time.Second
    localAdaptiveRecoverySamples = 2
    localAdaptiveHighSamples = 2
    localAdaptiveDefaultGrowthCPU = 75.0
    localAdaptiveHighCPU = 85.0
    localUnifiedAGrowthCPU = 85.0
    retainedGrowthCPU = 82.0 // leave 3 points of margin below the 85% pressure threshold
)
// One fresh sample per decision interval. A cached observation must not
// repeatedly retire workers. Once pressure has caused retirement, wait
// for sustained headroom before allowing growth again.
type localAdaptiveCPUFeedback struct {
    last uint64
    seen bool
    high,low int
    recovering bool
}
func(f *localAdaptiveCPUFeedback)observe(s localCPUSample)(retire,grow bool){
    return f.observeWithGrowthCPU(s,localAdaptiveDefaultGrowthCPU)
}
func(f *localAdaptiveCPUFeedback)observeWithGrowthCPU(s localCPUSample,growthCPU float64)(retire,grow bool){
    cpu,known:=s.busy,s.known
    if !known{
        f.high=0;f.low=0;f.recovering=true
        return false,false
    }
    if !f.seen||s.sequence!=f.last{
        f.seen=true;f.last=s.sequence
        switch {
        case cpu>=localAdaptiveHighCPU:
            f.high++;f.low=0
            if f.high>=localAdaptiveHighSamples{
                f.recovering=true
                return true,false
            }
        case cpu<growthCPU:
            f.high=0;f.low++
            if f.low>=localAdaptiveRecoverySamples{f.recovering=false}
        default:
            f.high=0;f.low=0
        }
    }
    return false,cpu<growthCPU&&!f.recovering
}


func newLocalAdaptiveGroup(ctx context.Context,min,max int,pending func()int,run func(<-chan struct{},func(bool)))*localAdaptiveGroup{
    return newLocalAdaptiveGroupWithCPU(ctx,min,max,pending,run,localHostCPU)
}
func newLocalAdaptiveGroupWithCPU(ctx context.Context,min,max int,pending func()int,run func(<-chan struct{},func(bool)),sample func()localCPUSample)*localAdaptiveGroup{
    return newLocalAdaptiveGroupWithFeedback(ctx,min,max,pending,run,sample,nil)
}
func newLocalAdaptiveGroupWithFeedback(ctx context.Context,min,max int,pending func()int,run func(<-chan struct{},func(bool)),sample func()localCPUSample,feedback func(time.Time,int,int,int,bool)(bool,bool))*localAdaptiveGroup{
    return newLocalAdaptiveGroupWithGrowthCPU(ctx,min,max,pending,run,sample,feedback,localAdaptiveDefaultGrowthCPU)
}
// Only READY unified A opts in to the higher growth threshold. Other
// callers retain the original 75% behavior and the same pressure guard.
func newLocalAdaptiveGroupWithGrowthCPU(ctx context.Context,min,max int,pending func()int,run func(<-chan struct{},func(bool)),sample func()localCPUSample,feedback func(time.Time,int,int,int,bool)(bool,bool),growthCPU float64)*localAdaptiveGroup{
    return newLocalAdaptiveGroupMode(ctx,min,max,pending,run,sample,feedback,growthCPU,-1)
}

// Each retained stage owns one second of a shared four-second adjustment
// cycle. Decisions use the same host CPU resource, not per-process CPU.
// No service or durable shared control state is introduced.
func retainedAdjustmentPhase(side string)int{
    switch side{case "a":return 0;case "b":return 1;case "c":return 2;case "reclaim":return 3}
    return -1
}
func retainedAdjustmentTurn(now time.Time,phase int)bool{
    return phase>=0&&phase<4&&int(now.Unix()%4)==phase
}
func newLocalAdaptiveGroupMode(ctx context.Context,min,max int,pending func()int,run func(<-chan struct{},func(bool)),sample func()localCPUSample,feedback func(time.Time,int,int,int,bool)(bool,bool),growthCPU float64,phase int)*localAdaptiveGroup{
    g:=&localAdaptiveGroup{ctx:ctx,min:min,max:max,pending:pending,run:run,sample:sample,feedback:feedback,growthCPU:growthCPU,retainedPhase:phase,
        active:make(map[chan struct{}]*localAdaptiveWorker),stop:make(chan struct{}),done:make(chan struct{})}
    g.mu.Lock()
    for i:=0;i<min;i++{g.startLocked()}
    g.mu.Unlock()
    go g.control()
    return g
}
func(g *localAdaptiveGroup)startLocked(){
    if len(g.active)>=g.max||g.ctx.Err()!=nil{return}
    retire:=make(chan struct{})
    state:=&localAdaptiveWorker{}
    g.active[retire]=state
    g.stats.Started++
    if len(g.active)>g.stats.Peak{g.stats.Peak=len(g.active)}
    g.wg.Add(1)
    go func(){
        defer g.wg.Done()
        defer func(){g.mu.Lock();delete(g.active,retire);g.mu.Unlock()}()
        g.run(retire,func(busy bool){g.mu.Lock();state.busy=busy;g.mu.Unlock()})
    }()
}
func(g *localAdaptiveGroup)retireLocked(){
    live:=0
    for _,state:=range g.active{if !state.retiring{live++}}
    if live<=g.min{return}
    // Never signal retirement to a busy worker. Retirement is idle-only.
    for ch,state:=range g.active{
        if !state.retiring&&!state.busy{state.retiring=true;close(ch);g.stats.Retired++;return}
    }
}
// A retained worker exits only after its current job. Never cancel a
// transaction. At most one retirement is outstanding per pool.
func(g *localAdaptiveGroup)retireRetainedLocked(allowBusy bool)bool{
    live:=0
    for _,state:=range g.active{
        if state.retiring{return false}
        live++
    }
    if live<=g.min{return false}
    for _,busy:=range []bool{false,true}{
        if busy&&!allowBusy{break}
        for ch,state:=range g.active{
            if state.busy==busy{
                state.retiring=true;close(ch);g.stats.Retired++;return true
            }
        }
    }
    return false
}
func(g *localAdaptiveGroup)control(){
    defer close(g.done)
    tick:=time.NewTicker(100*time.Millisecond)
    defer tick.Stop()
    pressure,idle:=0,0
    var feedback localAdaptiveCPUFeedback
    var lastReport,lastAdjustment time.Time
    closing:=g.stop
    draining:=false
    for{
        select{
        case <-g.ctx.Done():return
        case <-closing:draining=true;closing=nil
        case <-tick.C:
            pending:=g.pending()
            sample:=g.sample()
            retire,grow:=feedback.observeWithGrowthCPU(sample,g.growthCPU)
            now:=time.Now()
            g.mu.Lock()
            if draining&&len(g.active)==0{g.mu.Unlock();return}
            available,busy:=0,0
            for _,state:=range g.active{
                if state.busy{busy++}else if !state.retiring{available++}
            }
            if pending>available{pressure++}else{pressure=0}
            if g.retainedPhase>=0{
                // Retire surplus capacity even if another worker is busy.
                if pending==0&&available>0{idle++}else{idle=0}
            }else if pending==0&&busy==0{idle++}else{idle=0}
            // Sustained pressure alone cannot authorize additional workers.
            // Reserve headroom for the rest of the host; unavailable CPU
            // telemetry suppresses growth, but existing work still drains.
            sqlGrow,sqlRetire:=true,false
            if g.feedback!=nil{sqlGrow,sqlRetire=g.feedback(now,len(g.active),busy,pending,grow&&!retire)}
            // CPU and throughput pressure suppress growth, never remove
            // productive capacity during an active queue drain. Retire only
            // after the entire pool has remained idle for its idle interval.
            before:=len(g.active)
            retiredBefore:=g.stats.Retired
            if g.retainedPhase>=0{
                // One adjustment per stage turn, with at least four
                // seconds between changes. Sustained >=85% host pressure
                // drains a worker at its next original boundary. Growth
                // needs real queued demand, sustained headroom and no
                // previous retirement still in flight.
                if retainedAdjustmentTurn(now,g.retainedPhase)&&now.Sub(lastAdjustment)>=4*time.Second{
                    high:=sample.known&&sample.busy>=localAdaptiveHighCPU&&feedback.recovering
                    switch{
                    case high:
                        if g.retireRetainedLocked(true){lastAdjustment=now;pressure=0;idle=0}
                    case time.Duration(idle)*100*time.Millisecond>=localAdaptiveIdleRetire:
                        if g.retireRetainedLocked(false){lastAdjustment=now;idle=0;pressure=0}
                    case grow&&!retire&&pressure>=10:
                        retiring:=false
                        for _,state:=range g.active{if state.retiring{retiring=true;break}}
                        if !retiring&&before<g.max{g.startLocked();lastAdjustment=now;pressure=0}
                    }
                }
            }else if time.Duration(idle)*100*time.Millisecond>=localAdaptiveIdleRetire{
                g.retireLocked()
                idle=0;pressure=0
            }else if grow&&sqlGrow&&!retire&&!sqlRetire&&pressure>=2{
                g.startLocked()
                pressure=0
            }
            after:=len(g.active)
            retired:=g.stats.Retired!=retiredBefore
            report:=g.feedback!=nil&&(after!=before||retired||now.Sub(lastReport)>=5*time.Second)
            g.mu.Unlock()
            if report{
                lastReport=now
                fmt.Printf("PATHFINDER_C1_SQL_ADAPTIVE workers=%d busy=%d eligible=%d available=%d cpu_percent=%.1f cpu_known=%t cpu_growth=%t throughput_growth=%t added=%t growth_cpu_threshold=%.1f retired=%t round_phase=%d\n",after,busy,pending,available,sample.busy,sample.known,grow&&!retire,sqlGrow&&!sqlRetire,after>before,g.growthCPU,retired,g.retainedPhase)
            }
        }
    }
}
// Close all input queues before calling drain. The controller can still
// respond to queued work until the final worker exits. WaitGroup.Wait runs
// only once the controller has stopped, excluding concurrent Add calls.
func(g *localAdaptiveGroup)drain()localAdaptiveStats{
    close(g.stop)
    <-g.done
    g.wg.Wait()
    g.mu.Lock();defer g.mu.Unlock()
    return g.stats
}
func localRetired(retire <-chan struct{})bool{
    select{case <-retire:return true;default:return false}
}
