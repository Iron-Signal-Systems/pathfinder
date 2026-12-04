package sensorc1

import (
    "context"
    "testing"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/go/internal/sensoringest"
)

func TestUnifiedReadySchedulerRegistrationAndCredits(t *testing.T){
    ctx,cancel:=context.WithCancel(context.Background());defer cancel()
    a:=newUnifiedReadyA(ctx,cancel,defaultLocalBulkLimits(),FrozenSummary{})
    s:=&localReadySegment{id:"a",stream:sensoringest.Observations}
    b:=&localReadySegment{id:"b",stream:sensoringest.Conntrack}
    original:=func(s *localReadySegment,key string)receiverReadyOriginal{
        return receiverReadyOriginal{segment:s,key:key,batch:localReadyBatch{LocalFrozenBatch:LocalFrozenBatch{UUID:key,Records:2500,Bytes:1000}}}
    }
    for _,o:=range []receiverReadyOriginal{original(s,"1"),original(s,"2"),original(s,"3"),original(s,"4"),original(s,"5"),original(b,"6")}{
        if err:=a.publish(o);err!=nil{t.Fatal(err)}
    }
    a.mu.Lock();a.bySegment[b.id].firstReady=time.Now().Add(-unifiedReadyPartialAge);j1:=a.takeLocked();j2:=a.takeLocked();j3:=a.takeLocked();a.mu.Unlock()
    if j1==nil||j2==nil||j3!=nil||j1.lane.segment!=s||j2.lane.segment!=b||len(j1.originals)!=4{t.Fatal("registration fence or unrelated family progress failed")}
    a.finish(j1,true,time.Second)
    a.mu.Lock();a.bySegment[s.id].firstReady=time.Now().Add(-unifiedReadyPartialAge);j3=a.takeLocked();a.mu.Unlock()
    if j3==nil||j3.originals[0].key!="5"{t.Fatal("registration did not unlock remaining originals")}
    a.finish(j2,true,time.Second);a.finish(j3,true,time.Second)
    if a.records!=0||a.source!=0||a.queued!=0||a.metrics.BulkPeakRecords!=12500{t.Fatalf("raw credit mismatch: %+v",a.metrics)}
    ok,_:=a.tryProjected(localBulkBudgetProjectedBytes)
    if !ok{t.Fatal("projected credit denied")}
    if ok,_=a.tryProjected(1);ok{t.Fatal("projected credit exceeded")}
    a.releaseProjected(localBulkBudgetProjectedBytes)
    if a.projected!=0{t.Fatal("projected credit leak")}
    a.closeSource()
    if j,e:=a.take(make(chan struct{}));j!=nil||e!=nil{t.Fatal("closed source did not drain")}
}

func TestUnifiedReadyPartialGroupingAndFailureCreditRelease(t *testing.T){
    ctx,cancel:=context.WithCancel(context.Background());defer cancel()
    a:=newUnifiedReadyA(ctx,cancel,defaultLocalBulkLimits(),FrozenSummary{})
    s:=&localReadySegment{id:"a",stream:sensoringest.Health}
    o:=receiverReadyOriginal{segment:s,key:"original",batch:localReadyBatch{LocalFrozenBatch:LocalFrozenBatch{UUID:"original",Records:1,Bytes:100}}}
    if err:=a.publish(o);err!=nil{t.Fatal(err)}
    a.mu.Lock();j:=a.takeLocked();a.mu.Unlock()
    if j!=nil{t.Fatal("partial group did not receive aggregation window")}
    a.closeSource()
    a.mu.Lock();j=a.takeLocked();a.mu.Unlock()
    if j==nil||len(j.originals)!=1{t.Fatal("EOF failed to release partial group")}
    a.finish(j,false,time.Second)
    if a.records!=0||a.source!=0||a.projected!=0||s==nil{t.Fatal("failed job leaked credits")}
    if j.lane.registered{t.Fatal("failed registration marked durable")}
}
