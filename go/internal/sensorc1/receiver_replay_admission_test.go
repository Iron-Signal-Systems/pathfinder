package sensorc1

import (
    "context"
    "errors"
    "sync/atomic"
    "testing"
    "time"
)

func TestReceiverReplayAdmissionPreservesDownstreamHeadroom(t *testing.T){
    g:=newReceiverReplayAdmission(32,nil)
    for seq:=uint64(1);seq<=40;seq++{
        g.observeLocked(localCPUSample{known:true,busy:35,sequence:seq})
    }
    if g.limit!=32{t.Fatalf("worker ceiling not reachable: %d",g.limit)}
    g.active=32
    for seq:=uint64(41);seq<=47;seq++{
        g.observeLocked(localCPUSample{known:true,busy:98,sequence:seq})
    }
    if g.limit>=8||g.active!=32{t.Fatalf("pressure changed owned work or failed to reduce admissions: active=%d limit=%d",g.active,g.limit)}
    previous:=g.limit
    g.observeLocked(localCPUSample{known:true,busy:98,sequence:47})
    g.observeLocked(localCPUSample{known:true,busy:0,sequence:46})
    if g.limit!=previous{t.Fatal("duplicate or stale sample changed admission")}
    g.observeLocked(localCPUSample{known:true,busy:60,sequence:48})
    if g.limit!=previous{t.Fatal("receiver grew into reserved downstream headroom")}
    g.observeLocked(localCPUSample{known:true,busy:30,sequence:49})
    if g.limit!=previous+1{t.Fatal("receiver did not resume growth")}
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
