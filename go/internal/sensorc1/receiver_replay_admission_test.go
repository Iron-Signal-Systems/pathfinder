package sensorc1

import (
    "context"
    "errors"
    "sync/atomic"
    "testing"
    "time"
)

func TestReceiverReplayAdmissionPreservesDownstreamHeadroom(t *testing.T) {
    g := newReceiverReplayAdmission(8,nil)
    var seq uint64
    feed := func(cpu float64, known bool) {
        seq++
        g.observeLocked(localCPUSample{known:known,busy:cpu,sequence:seq})
    }
    for i:=0;i<40;i++ {
        g.active=g.limit
        feed(45,true)
    }
    if g.limit!=8 { t.Fatalf("worker ceiling not reachable: %d",g.limit) }
    g.active=8
    for i:=0;i<40;i++ { feed(97,true) }
    if g.limit!=1 || g.active!=8 { t.Fatalf("pressure interrupted ownership or did not reduce admission: active=%d limit=%d",g.active,g.limit) }
    g.active=1
    g.observeLocked(localCPUSample{known:true,busy:0,sequence:seq})
    g.observeLocked(localCPUSample{known:true,busy:0,sequence:seq-1})
    if g.limit!=1 { t.Fatal("duplicate or stale sample changed admission") }
    for i:=0;i<12;i++ { feed(81,true) }
    if g.limit!=1 { t.Fatal("receiver grew without sustained headroom") }
    for i:=0;i<12;i++ { feed(40,true) }
    if g.limit<=1 { t.Fatal("receiver did not resume growth") }
    feed(0,false)
    if g.limit!=1 || g.cpuCount!=0 || g.active!=1 { t.Fatal("unknown telemetry did not reset budget without interrupting work") }
}

func TestReceiverAdmissionBenchmark17Oscillation(t *testing.T) {
    // Repeated observed benchmark-17 CPU sequence: two low samples
    // followed by two bursts. It must not recreate the 1/2/3/2/1 cycle.
    g := newReceiverReplayAdmission(8,nil)
    trace:=[]float64{29.5,41.6,80.3,79.7,31.4,40.1,75.7,73.4,48.1,43.0,79.3,78.4,25.3,39.8,75,77}
    for i:=0;i<80;i++ {
        old:=g.limit
        g.active=g.limit
        g.observeLocked(localCPUSample{known:true,busy:trace[i%len(trace)],sequence:uint64(i+1)})
        if g.limit<old { t.Fatalf("transient burst reduced permit %d to %d",old,g.limit) }
    }
    if g.limit!=8 { t.Fatalf("trace failed to reach configured ceiling: %d",g.limit) }
}

func TestPreparationAdmissionHonorsDownstreamPressureAndDemand(t *testing.T) {
    blocked:=0
    g:=newPreparationAdmission(16,nil,func()int{return blocked})
    for seq:=uint64(1);seq<=30;seq++ {
        g.active=0
        g.observeLocked(localCPUSample{known:true,busy:40,sequence:seq})
    }
    if g.limit!=2 { t.Fatalf("unused preparation permits grew: %d",g.limit) }
    blocked=1
    for seq:=uint64(31);seq<=60;seq++ {
        g.active=g.limit
        g.observeLocked(localCPUSample{known:true,busy:40,sequence:seq})
    }
    if g.limit!=2 { t.Fatal("grew despite downstream pressure") }
    blocked=0
    for seq:=uint64(61);seq<=120;seq++ {
        g.active=g.limit
        g.observeLocked(localCPUSample{known:true,busy:40,sequence:seq})
    }
    if g.limit!=16 { t.Fatalf("preparation did not recover: %d",g.limit) }
}

func TestReceiverReplayAdmissionWaitsForDurableBoundary(t *testing.T){
    var sequence atomic.Uint64
    g:=newReceiverReplayAdmission(32,func()localCPUSample{
        return localCPUSample{known:true,busy:95,sequence:sequence.Load()}
    })
    ctx,cancel:=context.WithTimeout(context.Background(),time.Second);defer cancel()
    release,err:=g.acquire(ctx);if err!=nil{t.Fatal(err)}
    acquired:=make(chan func(),1)
    go func(){r,e:=g.acquire(ctx);if e==nil{acquired<-r}}()
    select{case <-acquired:t.Fatal("admitted while previous original owned");case <-time.After(50*time.Millisecond):}
    release()
    select{
    case r:=<-acquired:r()
    case <-ctx.Done():t.Fatal("did not resume after completed original")
    }
    release,err=g.acquire(ctx);if err!=nil{t.Fatal(err)}
    short,stop:=context.WithTimeout(ctx,20*time.Millisecond);defer stop()
    if _,err=g.acquire(short);!errors.Is(err,context.DeadlineExceeded){t.Fatalf("blocked acquisition cancellation: %v",err)}
    release()
}

func TestReplayBacklogSteersOnlyAdmission(t *testing.T){
    g:=newReceiverReplayAdmission(8,nil)
    var backlog int64=400000
    known:=true
    g.backlog=func()(int64,bool){return backlog,known}
    var seq uint64
    feed:=func(n int,cpu float64){
        for i:=0;i<n;i++{seq++;g.active=g.limit;g.observeLocked(localCPUSample{known:true,busy:cpu,sequence:seq})}
    }
    feed(40,80)
    if g.limit!=8{t.Fatalf("starved downstream did not permit growth: %d",g.limit)}
    backlog=3000000
    feed(40,80)
    if g.limit!=1{t.Fatalf("high backlog did not reserve downstream CPU: %d",g.limit)}
    backlog=1000000
    feed(20,40)
    if g.limit!=1{t.Fatal("backlog hysteresis released early")}
    backlog=400000
    feed(40,80)
    if g.limit!=8{t.Fatal("downstream drain did not recover capacity")}
    known=false
    g.limit=1
    feed(30,80)
    if g.limit!=1{t.Fatal("stale feedback allowed special growth")}
}
func TestParseReplayBacklog(t *testing.T){
    now:=time.Unix(100,0)
    cases:=[]struct{raw string; want int64; ok bool}{
        {"100 900 300",600,true},{"98 300 400",0,true},
        {"94 900 300",0,false},{"102 900 300",0,false},
        {"100 -1 300",0,false},{"100 1001 300",0,false},
        {"100 900 1001",0,false},{"100 900",0,false},{"100 900 x",0,false},
    }
    for _,c:=range cases{
        got,ok:=parseReplayBacklog(c.raw,now,1000)
        if got!=c.want||ok!=c.ok{t.Fatalf("%q: %d %t",c.raw,got,ok)}
    }
}
