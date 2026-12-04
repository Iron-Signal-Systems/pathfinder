package sensorc1

import (
    "context"
    "fmt"
    "sync"
    "time"
)

// Replay is an artificial unbounded source. Leave CPU headroom for A and
// B instead of racing all 77 archived streams to completion. The range
// remains 1..max; only acquisition of the NEXT original is controlled.
// No owned original is interrupted and no worker is retired by pressure.
type receiverReplayAdmission struct {
    mu sync.Mutex
    max,limit,active int
    seen bool
    sequence uint64
    changed chan struct{}
    sample func()localCPUSample
    preparation bool
    downstream func()int
}

func newReceiverReplayAdmission(max int,sample func()localCPUSample)*receiverReplayAdmission{
    return &receiverReplayAdmission{max:max,limit:1,changed:make(chan struct{}),sample:sample}
}

// Preparation holds a permit only for an individual original. SQL demand
// is a downstream signal, not a reason to cancel a prepared record.
func newPreparationAdmission(max int,sample func()localCPUSample,downstream func()int)*receiverReplayAdmission{
    g:=newReceiverReplayAdmission(max,sample)
    g.preparation=true;g.downstream=downstream
    return g
}

func(g *receiverReplayAdmission)signalLocked(){
    close(g.changed)
    g.changed=make(chan struct{})
}

// A/B may grow below 75%. Replay grows only with a larger reserve and
// backs off before it consumes that downstream growth headroom.
// Reduce admission, NOT active work. Existing batches release naturally.
func(g *receiverReplayAdmission)observeLocked(s localCPUSample){
    if g.seen&&s.sequence<=g.sequence{return}
    g.seen=true;g.sequence=s.sequence
    old:=g.limit
    if g.preparation{
        pressure:=g.downstream!=nil&&g.downstream()>0
        switch{
        case !s.known:g.limit=1
        case s.busy>=85:g.limit=max(1,g.limit-(g.limit+3)/4)
        case pressure&&s.busy>=70:g.limit=max(1,g.limit-1)
        case !pressure&&s.busy<75:g.limit=min(g.max,g.limit+1)
        case pressure&&s.busy<55:g.limit=min(g.max,g.limit+1)
        }
    }else{switch {
    case !s.known:
        g.limit=1
    case s.busy>=85:
        g.limit=max(1,g.limit-(g.limit+3)/4)
    case s.busy>=70:
        g.limit=max(1,g.limit-1)
    case s.busy<55:
        g.limit=min(g.max,g.limit+1)
    }
    }
    if old!=g.limit{
        g.signalLocked()
        stage:="RECEIVER";if g.preparation{stage="PREPARATION"}
        fmt.Printf("PATHFINDER_C1_%s_ADMISSION limit=%d active=%d cpu_percent=%.1f cpu_known=%t\n",stage,g.limit,g.active,s.busy,s.known)
    }
}

func(g *receiverReplayAdmission)acquire(ctx context.Context)(func(),error){
    for{
        if err:=ctx.Err();err!=nil{return nil,err}
        sample:=g.sample()
        g.mu.Lock()
        g.observeLocked(sample)
        if g.active<g.limit{
            g.active++
            g.mu.Unlock()
            return func(){
                g.mu.Lock()
                g.active--
                g.signalLocked()
                g.mu.Unlock()
            },nil
        }
        changed:=g.changed
        g.mu.Unlock()
        // A new sample can permit work even if no current holder exits.
        timer:=time.NewTimer(100*time.Millisecond)
        select{
        case <-ctx.Done():timer.Stop();return nil,ctx.Err()
        case <-changed:timer.Stop()
        case <-timer.C:
        }
    }
}
