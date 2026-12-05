package sensorc1

import (
    "context"
    "fmt"
    "sync"
    "time"
)

const (
    replayCPUWindow = 5
    replayLowWindows = 2
    replayHighWindows = 3
    replayAdjustCooldown = 3
    replayGrowCPU = 75.0
    replayReduceCPU = 88.0
)

// The worker pool owns segment/queue concurrency; this gate owns only
// admission of the next original. Never interrupt owned work. A rolling
// host CPU window and hysteresis prevent the two controls from repeatedly
// starving each other on transient one-second CPU bursts.
type receiverReplayAdmission struct {
    mu sync.Mutex
    max, limit, active int
    seen bool
    sequence uint64
    changed chan struct{}
    sample func() localCPUSample
    preparation bool
    downstream func() int
    backlog func() (int64,bool)
    backedUp bool
    cpuWindow [replayCPUWindow]float64
    cpuCount, cpuNext int
    cpuSum float64
    low, high, cooldown int
}

func newReceiverReplayAdmission(max int, sample func() localCPUSample) *receiverReplayAdmission {
    return &receiverReplayAdmission{max:max, limit:1, changed:make(chan struct{}), sample:sample}
}

// Preparation additionally respects bounded SQL admission. Credits and
// the downstream queue remain authoritative; CPU feedback cannot bypass them.
func newPreparationAdmission(max int, sample func() localCPUSample, downstream func() int) *receiverReplayAdmission {
    g := newReceiverReplayAdmission(max,sample)
    g.preparation = true
    g.downstream = downstream
    return g
}

func (g *receiverReplayAdmission) signalLocked() {
    close(g.changed)
    g.changed = make(chan struct{})
}

func (g *receiverReplayAdmission) resetCPULocked() {
    g.cpuWindow = [replayCPUWindow]float64{}
    g.cpuCount, g.cpuNext, g.low, g.high, g.cooldown = 0,0,0,0,0
    g.cpuSum = 0
}

func (g *receiverReplayAdmission) observeLocked(s localCPUSample) {
    if g.seen && s.sequence <= g.sequence { return }
    g.seen = true
    g.sequence = s.sequence
    old := g.limit
    pressure := g.preparation && g.downstream != nil && g.downstream() > 0
    backlog, backlogKnown := int64(0),false
    if g.backlog != nil {
        backlog,backlogKnown = g.backlog()
        switch {
        case !backlogKnown: g.backedUp = false
        case backlog >= 2000000: g.backedUp = true
        case backlog <= 500000: g.backedUp = false
        }
    }
    growCPU,reduceCPU := replayGrowCPU,replayReduceCPU
    if backlogKnown && !g.backedUp && backlog <= 500000 { growCPU = 82 }
    if g.backedUp { reduceCPU = 75 }
    pressure = pressure || g.backedUp
    mean := s.busy
    reason := "hold"
    if !s.known {
        // Missing telemetry is conservative. Owned originals still drain.
        g.resetCPULocked()
        g.limit = 1
        reason = "cpu_unknown"
    } else {
        if g.cpuCount == replayCPUWindow {
            g.cpuSum -= g.cpuWindow[g.cpuNext]
        } else {
            g.cpuCount++
        }
        g.cpuWindow[g.cpuNext] = s.busy
        g.cpuSum += s.busy
        g.cpuNext = (g.cpuNext+1)%replayCPUWindow
        mean = g.cpuSum/float64(g.cpuCount)
        if g.cpuCount == replayCPUWindow {
            if g.cooldown > 0 {
                g.cooldown--
            }
            switch {
            case mean >= reduceCPU:
                g.high++
                g.low = 0
            case mean < growCPU && !pressure:
                g.low++
                g.high = 0
            default:
                g.low, g.high = 0,0
            }
            if g.cooldown == 0 {
                switch {
                case g.high >= replayHighWindows && g.limit > 1:
                    // Do not keep unused permits while sustained pressure
                    // exists; step down one from the actual occupied budget.
                    g.limit = max(1,min(g.limit,g.active+1)-1)
                    reason = "sustained_cpu"
                case g.low >= replayLowWindows && g.active+1 >= g.limit && g.limit < g.max:
                    g.limit++
                    reason = "sustained_headroom"
                }
            }
        }
    }
    if old != g.limit {
        g.low, g.high = 0,0
        g.cooldown = replayAdjustCooldown
        g.signalLocked()
        stage := "RECEIVER"
        if g.preparation { stage = "PREPARATION" }
        fmt.Printf("PATHFINDER_C1_%s_ADMISSION limit=%d active=%d cpu_percent=%.1f cpu_known=%t cpu_mean=%.1f cpu_samples=%d downstream_blocked=%t backlog_known=%t backlog_records=%d reason=%s\n",stage,g.limit,g.active,s.busy,s.known,mean,g.cpuCount,pressure,backlogKnown,backlog,reason)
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
