package sensorc1

import (
    "context"
    "errors"
    "sync/atomic"
    "testing"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/go/internal/sensoringest"
    "github.com/Iron-Signal-Systems/pathfinder/go/internal/sensorsor"
)

type testBulkCommitter struct{
    commit func(context.Context,*localBulkGroup)(localBulkCommitResult,error)
    closed *atomic.Int64
}
func(w *testBulkCommitter)commitBulkGroup(c context.Context,g *localBulkGroup)(localBulkCommitResult,error){return w.commit(c,g)}
func(w *testBulkCommitter)Close(context.Context)error{w.closed.Add(1);return nil}

func TestLocalBulkDispatcherAgeAndFinalDrain(t *testing.T){
    ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
    limits:=defaultLocalBulkLimits();limits.Age=50*time.Millisecond
    plans:=[]sensorsor.BatchSQL{
        localPoolPlan(t,sensoringest.Health,1),
        localPoolPlan(t,sensoringest.Health,2),
        localPoolPlan(t,sensoringest.Conntrack,1),
    }
    var closed,opened atomic.Int64
    committed:=make(chan int,4)
    metrics,err:=runLocalBulkPool(ctx,LocalPoolOptions{MinWorkers:1,MaxWorkers:2,QueuePerFamily:4},limits,
        func(context.Context)(localBulkCommitter,error){
            opened.Add(1)
            return &testBulkCommitter{closed:&closed,commit:func(c context.Context,g *localBulkGroup)(localBulkCommitResult,error){
                committed<-len(g.plans)
                return localBulkCommitResult{NewBatches:int64(len(g.plans)),NewRecords:int64(g.records),CopyCalls:1},nil
            }},nil
        },func(c context.Context,emit func(sensorsor.BatchSQL)error,_ func()int)error{
            for _,p:=range plans[:2]{if err:=emit(p);err!=nil{return err}}
            // The source is still open: sparse traffic must not wait for EOF.
            select{
            case n:=<-committed:if n!=2{return errors.New("age flush did not aggregate originals")}
            case <-c.Done():return c.Err()
            }
            return emit(plans[2])
        })
    if err!=nil{t.Fatal(err)}
    if opened.Load()!=closed.Load()||metrics.PeakWorkers>2{t.Fatalf("worker lifetime: %+v",metrics)}
    if f:=metrics.Families["health"];f.BulkGroups!=1||f.BulkSQLUnits!=1||f.CommittedRecords!=2||f.PeakGroupRecords!=2{
        t.Fatalf("health grouping: %+v",f)
    }
    if f:=metrics.Families["conntrack"];f.CommittedRecords!=1||f.BulkGroups!=1{t.Fatalf("final partial: %+v",f)}
    if metrics.BulkPeakRecords<2||metrics.BulkPeakRecords>localBulkBudgetRecords||metrics.BulkPeakProjectedBytes>localBulkBudgetProjectedBytes{
        t.Fatalf("credit accounting: %+v",metrics)
    }
}

func TestLocalBulkGroupRemainsOneSQLUnit(t *testing.T){
    a:=localPoolPlan(t,sensoringest.Health,1)
    b:=localPoolPlan(t,sensoringest.Health,2)
    ma,err:=measureLocalBulkPlan(a,localBulkMaxProjectedBytes);if err!=nil{t.Fatal(err)}
    mb,err:=measureLocalBulkPlan(b,localBulkMaxProjectedBytes);if err!=nil{t.Fatal(err)}
    // Exceed the former 32 MiB split threshold without exceeding the new group limit.
    ma.bytes=64<<20
    g,err:=newLocalBulkGroup(defaultLocalBulkLimits());if err!=nil{t.Fatal(err)}
    for _,m:=range []localBulkMeasured{ma,mb}{
        if ok,err:=g.tryAddMeasured(m,time.Now());err!=nil||!ok{t.Fatalf("group: %v %v",ok,err)}
    }
    units:=splitLocalBulkGroup(g)
    if len(units)!=1||units[0]!=g||units[0].records!=g.records||
       units[0].projectedBytes!=g.projectedBytes||
       units[0].plans[0].BatchUUID!=a.BatchUUID||units[0].plans[1].BatchUUID!=b.BatchUUID{
        t.Fatal("group was subdivided or original identities changed")
    }
    ledger:=localBulkBudget{}
    ledger.add(ma);ledger.add(mb);ledger.release(units[0])
    if ledger!=(localBulkBudget{}){t.Fatalf("credit leak: %+v",ledger)}
    ledger.projected=localBulkBudgetProjectedBytes
    if ledger.fits(ma){t.Fatal("exhausted credit accepted original")}
}

func TestLocalBulkDispatcherCancelsOnSQLFailure(t *testing.T){
    ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
    limits:=defaultLocalBulkLimits();limits.Records=1
    a:=localPoolPlan(t,sensoringest.Health,1)
    injected:=errors.New("bulk SQL failure")
    var closed atomic.Int64
    m,err:=runLocalBulkPool(ctx,LocalPoolOptions{MinWorkers:1,MaxWorkers:1,QueuePerFamily:4},limits,
        func(context.Context)(localBulkCommitter,error){
            return &testBulkCommitter{closed:&closed,commit:func(context.Context,*localBulkGroup)(localBulkCommitResult,error){
                return localBulkCommitResult{},injected
            }},nil
        },func(c context.Context,emit func(sensorsor.BatchSQL)error,_ func()int)error{
            if err:=emit(a);err!=nil{return err}
            <-c.Done();return c.Err()
        })
    if !errors.Is(err,injected)||closed.Load()!=1||m.Families["health"].CommittedRecords!=0{
        t.Fatalf("failure/cleanup: %+v %v",m,err)
    }
}

func TestLocalBulkFull250KUnit(t *testing.T){
    if localBulkSQLUnitRecords!=250000||localBulkSQLUnitProjectedBytes!=1<<30||localBulkMaxSourceBytes!=1<<30{
        t.Fatal("incorrect bulk ceilings")
    }
    g,err:=newLocalBulkGroup(defaultLocalBulkLimits());if err!=nil{t.Fatal(err)}
    // Test scheduling metadata, not a real evidence projection. No 1 GiB allocation.
    g.records=250000;g.sourceBytes=512<<20;g.projectedBytes=1<<30
    g.plans=[]sensorsor.BatchSQL{localPoolPlan(t,sensoringest.Health,1)}
    units:=splitLocalBulkGroup(g)
    if len(units)!=1||units[0]!=g||!g.due(time.Now()){t.Fatal("250K group must remain one SQL transaction unit")}
}
