package sensorc1

import (
    "context"
    "errors"
    "sync/atomic"
    "testing"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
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
    if a.records!=0||a.source!=0||a.projected!=0{t.Fatal("failed job leaked credits")}
    if j.lane.registered{t.Fatal("failed registration marked durable")}
}

func TestUnifiedReadyWorkerOwnsProjectionThroughCommit(t *testing.T){
    for _,failSQL:=range []bool{false,true}{
        t.Run(map[bool]string{false:"commit",true:"rollback"}[failSQL],func(t *testing.T){
            ctx,cancel:=context.WithTimeout(context.Background(),2*time.Second);defer cancel()
            a:=newUnifiedReadyA(ctx,cancel,defaultLocalBulkLimits(),FrozenSummary{ByStream:map[sensoringest.Stream]int64{}})
            p1,p2:=localPoolPlan(t,sensoringest.Health,1),localPoolPlan(t,sensoringest.Health,2)
            if p1.SegmentUUID!=p2.SegmentUUID{t.Fatal("fixture requires same segment")}
            seg:=&localReadySegment{id:p1.SegmentUUID,stream:sensoringest.Health}
            plans:=map[string]sensorsor.BatchSQL{p1.BatchUUID:p1,p2.BatchUUID:p2}
            for _,p:=range []sensorsor.BatchSQL{p1,p2}{
                o:=receiverReadyOriginal{segment:seg,key:p.BatchUUID,batch:localReadyBatch{LocalFrozenBatch:LocalFrozenBatch{UUID:p.BatchUUID,Records:p.Evidence.Count,Bytes:p.Bytes}}}
                if err:=a.publish(o);err!=nil{t.Fatal(err)}
            }
            a.closeSource()
            a.mu.Lock();j:=a.takeLocked();a.mu.Unlock()
            if j==nil||len(j.originals)!=2{t.Fatal("missing original group")}
            calls,preps:=0,0
            injected:=errors.New("injected commit failure")
            var closed atomic.Int64
            w:=&testBulkCommitter{closed:&closed,commit:func(_ context.Context,g *localBulkGroup)(localBulkCommitResult,error){
                calls++
                if preps!=2||len(g.plans)!=2||g.plans[0].Evidence!=p1.Evidence||g.plans[1].Evidence!=p2.Evidence{t.Fatal("worker changed projection ownership or grouping")}
                if failSQL{return localBulkCommitResult{},injected}
                return localBulkCommitResult{NewBatches:2,NewRecords:int64(g.records),CopyCalls:1},nil
            }}
            err:=a.process(w,j,func(o receiverReadyOriginal)(sensorsor.BatchSQL,error){preps++;return plans[o.key],nil})
            if failSQL&&!errors.Is(err,injected)||!failSQL&&err!=nil{t.Fatalf("commit result: %v",err)}
            if preps!=2||calls!=1||a.records!=0||a.source!=0||a.projected!=0{t.Fatalf("ownership/credits: preps=%d calls=%d records=%d source=%d projected=%d",preps,calls,a.records,a.source,a.projected)}
            if j.lane.registered==failSQL{t.Fatal("registration outcome mismatch")}
            f:=a.metrics.Families["health"]
            if failSQL&&f.CommittedRecords!=0||!failSQL&&f.CommittedBatches!=2{t.Fatalf("false completion: %+v",f)}
        })
    }
}
