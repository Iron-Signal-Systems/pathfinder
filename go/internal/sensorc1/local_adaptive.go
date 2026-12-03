package sensorc1

// Local concurrency is a budget, not a throughput target. One controller
// is used by preparation, writer and independent B. Retirement is cooperative:
// workers finish their owned batch before closing a connection or returning.
import (
    "context"
    "sync"
    "time"
)

type localAdaptiveStats struct { Started, Peak, Retired int }
type localAdaptiveGroup struct {
    ctx context.Context
    min,max int
    pending func() int
    run func(<-chan struct{})
    sample func() (float64,bool)
    mu sync.Mutex
    wg sync.WaitGroup
    active map[chan struct{}]bool
    stats localAdaptiveStats
    stop,done chan struct{}
}
func newLocalAdaptiveGroup(ctx context.Context,min,max int,pending func()int,run func(<-chan struct{}))*localAdaptiveGroup{
    return newLocalAdaptiveGroupWithCPU(ctx,min,max,pending,run,localHostCPU)
}
func newLocalAdaptiveGroupWithCPU(ctx context.Context,min,max int,pending func()int,run func(<-chan struct{}),sample func()(float64,bool))*localAdaptiveGroup{
    g:=&localAdaptiveGroup{ctx:ctx,min:min,max:max,pending:pending,run:run,sample:sample,
        active:make(map[chan struct{}]bool),stop:make(chan struct{}),done:make(chan struct{})}
    g.mu.Lock()
    for i:=0;i<min;i++{g.startLocked()}
    g.mu.Unlock()
    go g.control()
    return g
}
func(g *localAdaptiveGroup)startLocked(){
    if len(g.active)>=g.max||g.ctx.Err()!=nil{return}
    retire:=make(chan struct{})
    g.active[retire]=false
    g.stats.Started++
    if len(g.active)>g.stats.Peak{g.stats.Peak=len(g.active)}
    g.wg.Add(1)
    go func(){
        defer g.wg.Done()
        defer func(){g.mu.Lock();delete(g.active,retire);g.mu.Unlock()}()
        g.run(retire)
    }()
}
func(g *localAdaptiveGroup)retireLocked(){
    live:=0
    for _,retiring:=range g.active{if !retiring{live++}}
    if live<=g.min{return}
    for ch,retiring:=range g.active{
        if !retiring{g.active[ch]=true;close(ch);g.stats.Retired++;return}
    }
}
func(g *localAdaptiveGroup)control(){
    defer close(g.done)
    tick:=time.NewTicker(100*time.Millisecond)
    defer tick.Stop()
    pressure,idle:=0,0
    for{
        select{
        case <-g.ctx.Done():return
        case <-g.stop:return
        case <-tick.C:
            pending:=g.pending()
            cpu,known:=g.sample()
            if pending>0{pressure++;idle=0}else{idle++;pressure=0}
            g.mu.Lock()
            // Sustained pressure alone cannot authorize additional workers.
            // Reserve headroom for the rest of the host; unavailable CPU
            // telemetry suppresses growth, but existing work still drains.
            if (known&&cpu>=85)||idle>=10{
                g.retireLocked()
                idle=0;pressure=0
            }else if known&&cpu<75&&pressure>=2{
                g.startLocked()
                pressure=0
            }
            g.mu.Unlock()
        }
    }
}
// Stop the controller BEFORE closing source queues and waiting for workers.
// This excludes all concurrent WaitGroup.Add calls during final drain.
func(g *localAdaptiveGroup)stopScaling(){close(g.stop);<-g.done}
func(g *localAdaptiveGroup)wait()localAdaptiveStats{
    g.wg.Wait()
    g.mu.Lock();defer g.mu.Unlock()
    return g.stats
}
func localRetired(retire <-chan struct{})bool{
    select{case <-retire:return true;default:return false}
}
