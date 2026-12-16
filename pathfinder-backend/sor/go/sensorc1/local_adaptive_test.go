package sensorc1

import(
    "context"
    "sync/atomic"
    "testing"
    "time"
)

func TestLocalAdaptiveHeadroomAndRetirement(t *testing.T){
    ctx,cancel:=context.WithTimeout(context.Background(),12*time.Second)
    defer cancel()
    var busy atomic.Int64
    var pending atomic.Int64
    var cpu atomic.Int64
    var known atomic.Bool
    pending.Store(10)
    cpu.Store(95)
    known.Store(true)
    group:=newLocalAdaptiveGroupWithCPU(ctx,1,3,func()int{return int(pending.Load())},
        func(retire <-chan struct{},setBusy func(bool)){
            setBusy(true)
            busy.Add(1)
            defer busy.Add(-1)
            select{case <-ctx.Done():case <-retire:}
        },func()localCPUSample{return localCPUSample{busy:float64(cpu.Load()),known:known.Load(),sequence:uint64(time.Now().Unix())}})
    await:=func(want int64){
        t.Helper()
        deadline:=time.Now().Add(5*time.Second)
        for busy.Load()!=want&&time.Now().Before(deadline){time.Sleep(10*time.Millisecond)}
        if busy.Load()!=want{t.Fatalf("active=%d want=%d",busy.Load(),want)}
    }
    await(1)
    time.Sleep(350*time.Millisecond)
    if busy.Load()!=1{t.Fatal("grew under host pressure")}
    known.Store(false)
    cpu.Store(20)
    time.Sleep(350*time.Millisecond)
    if busy.Load()!=1{t.Fatal("grew without valid host telemetry")}
    known.Store(true)
    await(3)
    cpu.Store(95)
    time.Sleep(2200*time.Millisecond)
    if busy.Load()!=3{t.Fatal("CPU pressure retired a worker with owned work")}
    pending.Store(0)
    cancel()
    stats:=group.drain()
    if stats.Peak!=3||stats.Started!=3||stats.Retired!=0||busy.Load()!=0{
        t.Fatalf("adaptive lifecycle mismatch: %+v active=%d",stats,busy.Load())
    }
}

func TestLocalAdaptiveDoesNotGrowWhenIdleCapacityCanServeQueue(t *testing.T){
    ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second)
    defer cancel()
    var pending atomic.Int64
    var active atomic.Int64
    var working atomic.Bool
    pending.Store(1)
    group:=newLocalAdaptiveGroupWithCPU(ctx,1,3,func()int{return int(pending.Load())},
        func(retire <-chan struct{},setBusy func(bool)){
            active.Add(1)
            defer active.Add(-1)
            ticker:=time.NewTicker(10*time.Millisecond);defer ticker.Stop()
            for{
                select{
                case <-ctx.Done():return
                case <-retire:return
                case <-ticker.C:setBusy(working.Load())
                }
            }
        },func()localCPUSample{return localCPUSample{busy:20,known:true,sequence:uint64(time.Now().Unix())}})
    time.Sleep(500*time.Millisecond)
    if active.Load()!=1{t.Fatalf("idle capacity did not prevent growth: %d",active.Load())}
    working.Store(true)
    deadline:=time.Now().Add(2*time.Second)
    for active.Load()<2&&time.Now().Before(deadline){time.Sleep(10*time.Millisecond)}
    if active.Load()<2{t.Fatal("busy worker did not allow queued work to scale")}
    cancel()
    stats:=group.drain()
    if stats.Peak<2||stats.Peak>3||active.Load()!=0{t.Fatalf("unexpected stats %+v",stats)}
}

func TestLocalAdaptiveCPUFeedbackSuppressesCachedSampleChurn(t *testing.T){
    var feedback localAdaptiveCPUFeedback
    check:=func(at time.Duration,cpu float64,known,wantRetire,wantGrow bool){
        t.Helper()
        retire,grow:=feedback.observe(localCPUSample{busy:cpu,known:known,sequence:uint64(at/time.Second)})
        if retire!=wantRetire||grow!=wantGrow{
            t.Fatalf("at %s cpu=%v known=%v retire/grow=%v/%v want=%v/%v",at,cpu,known,retire,grow,wantRetire,wantGrow)
        }
    }
    check(0,40,true,false,true)
    check(time.Second,95,true,false,false)
    for i:=1;i<10;i++{check(time.Second+time.Duration(i)*100*time.Millisecond,95,true,false,false)}
    check(2*time.Second,95,true,true,false)
    for i:=1;i<10;i++{check(2*time.Second+time.Duration(i)*100*time.Millisecond,95,true,false,false)}
    check(3*time.Second,95,true,true,false)
    check(4*time.Second,45,true,false,false)
    check(4100*time.Millisecond,45,true,false,false)
    check(5*time.Second,45,true,false,true)
    check(5100*time.Millisecond,0,false,false,false)
    check(6*time.Second,40,true,false,false)
    check(7*time.Second,40,true,false,true)
}

func TestLocalAdaptiveFeedbackDelayedSampleCannotRetireTwice(t *testing.T){
    var f localAdaptiveCPUFeedback
    high:=localCPUSample{busy:95,known:true,sequence:42}
    if retire,grow:=f.observe(high);retire||grow{t.Fatal("first high observation acted")}
    for i:=0;i<100;i++{
        if retire,grow:=f.observe(high);retire||grow{t.Fatal("repeated high observation acted")}
    }
    high.sequence++
    if retire,grow:=f.observe(high);!retire||grow{t.Fatal("second distinct high observation did not retire")}
    for i:=0;i<100;i++{
        if retire,grow:=f.observe(high);retire||grow{t.Fatal("same observation retired more than once")}
    }
    low:=localCPUSample{busy:35,known:true,sequence:44}
    for i:=0;i<100;i++{
        if retire,grow:=f.observe(low);retire||grow{t.Fatal("single recovery observation permitted growth")}
    }
    low.sequence++
    if retire,grow:=f.observe(low);retire||!grow{t.Fatal("sustained recovery did not allow growth")}
}

func TestRetainedGrowthThresholdAndRecovery(t *testing.T){
    sample:=func(seq uint64,cpu float64,known bool)localCPUSample{
        return localCPUSample{sequence:seq,busy:cpu,known:known}
    }
    // Native pools reserve three points of host CPU headroom below
    // the 85% pressure guard. Check both exact boundaries.
    for _,cpu:=range []float64{74,75,80,81.9,82,84.9,85,90}{
        var f localAdaptiveCPUFeedback
        retire,grow:=f.observeWithGrowthCPU(sample(1,cpu,true),retainedGrowthCPU)
        if retire||grow!=(cpu<82){t.Fatalf("cpu=%v retire=%t grow=%t",cpu,retire,grow)}
    }
    var f localAdaptiveCPUFeedback
    f.observeWithGrowthCPU(sample(1,85,true),retainedGrowthCPU)
    if retire,grow:=f.observeWithGrowthCPU(sample(2,85,true),retainedGrowthCPU);!retire||grow{t.Fatal("retained pressure guard was weakened")}
    if _,grow:=f.observeWithGrowthCPU(sample(3,81,true),retainedGrowthCPU);grow{t.Fatal("retained pool recovered without two fresh samples")}
    for i:=0;i<10;i++{
        if _,grow:=f.observeWithGrowthCPU(sample(3,81,true),retainedGrowthCPU);grow{t.Fatal("cached sample authorized recovery")}
    }
    if _,grow:=f.observeWithGrowthCPU(sample(4,81,true),retainedGrowthCPU);!grow{t.Fatal("retained headroom did not authorize growth")}
    if _,grow:=f.observeWithGrowthCPU(sample(5,0,false),retainedGrowthCPU);grow{t.Fatal("missing telemetry authorized growth")}
}

func TestRetainedRoundRobinAdjustmentTurns(t *testing.T){
 for sec:=int64(0);sec<16;sec++{
  now:=time.Unix(1000+sec,500000000)
  turns:=0
  for _,side:=range []string{"a","b","c","reclaim"}{
   if retainedAdjustmentTurn(now,retainedAdjustmentPhase(side)){turns++}
  }
  if turns!=1{t.Fatalf("expected one adjustment turn, got %d",turns)}
 }
 if retainedAdjustmentTurn(time.Unix(1000,0),retainedAdjustmentPhase("other")){t.Fatal("unknown phase")}
}
func TestRetainedRetirementDrainsOwnedWork(t *testing.T){
 a,b,c:=make(chan struct{}),make(chan struct{}),make(chan struct{})
 g:=localAdaptiveGroup{min:1,active:map[chan struct{}]*localAdaptiveWorker{
  a:{busy:true},b:{busy:true},c:{busy:false},
 }}
 if !g.retireRetainedLocked(true)||!localRetired(c)||localRetired(a)||localRetired(b){t.Fatal("must retire idle first")}
 if g.retireRetainedLocked(true){t.Fatal("overlapping retirement")}
 delete(g.active,c)
 if g.retireRetainedLocked(false){t.Fatal("idle policy retired busy work")}
 if !g.retireRetainedLocked(true)||localRetired(a)==localRetired(b){t.Fatal("pressure must mark exactly one busy worker for boundary retirement")}
 for ch,state:=range g.active{if state.retiring{delete(g.active,ch)}}
 if g.retireRetainedLocked(true){t.Fatal("retired below minimum")}
}
