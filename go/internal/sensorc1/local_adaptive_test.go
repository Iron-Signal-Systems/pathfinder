package sensorc1

import(
    "context"
    "sync/atomic"
    "testing"
    "time"
)

func TestLocalAdaptiveHeadroomAndRetirement(t *testing.T){
    ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second)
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
        },func()(float64,bool){return float64(cpu.Load()),known.Load()})
    await:=func(want int64){
        t.Helper()
        deadline:=time.Now().Add(2*time.Second)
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
    await(1)
    pending.Store(0)
    cancel()
    stats:=group.drain()
    if stats.Peak!=3||stats.Started!=3||stats.Retired!=2||busy.Load()!=0{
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
        },func()(float64,bool){return 20,true})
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
