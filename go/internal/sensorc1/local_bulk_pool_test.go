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

func TestLocalBulkGroupSplitsWithoutLosingOriginals(t *testing.T){
    a:=localPoolPlan(t,sensoringest.Health,1)
    b:=localPoolPlan(t,sensoringest.Health,2)
    ma,err:=measureLocalBulkPlan(a,localBulkMaxProjectedBytes);if err!=nil{t.Fatal(err)}
    mb,err:=measureLocalBulkPlan(b,localBulkMaxProjectedBytes);if err!=nil{t.Fatal(err)}
    // Artificial byte pressure exercises split metadata only.
    ma.bytes=localBulkSQLUnitProjectedBytes
    g,err:=newLocalBulkGroup(defaultLocalBulkLimits());if err!=nil{t.Fatal(err)}
    for _,m:=range []localBulkMeasured{ma,mb}{
        if ok,err:=g.tryAddMeasured(m,time.Now());err!=nil||!ok{t.Fatalf("group: %v %v",ok,err)}
    }
    units:=splitLocalBulkGroup(g)
    if len(units)!=2||units[0].records+units[1].records!=g.records||
       units[0].projectedBytes+units[1].projectedBytes!=g.projectedBytes||
       units[0].plans[0].BatchUUID!=a.BatchUUID||units[1].plans[0].BatchUUID!=b.BatchUUID{
        t.Fatal("split did not preserve original identity and credits")
    }
    ledger:=localBulkBudget{}
    ledger.add(ma);ledger.add(mb);ledger.release(units[0]);ledger.release(units[1])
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
