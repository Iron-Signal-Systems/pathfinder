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

func TestLocalBulkContinuousDispatchWhileRegistrationInFlight(t *testing.T){
    ctx,cancel:=context.WithTimeout(context.Background(),8*time.Second);defer cancel()
    limits:=defaultLocalBulkLimits()
    a:=localPoolPlan(t,sensoringest.Health,1)
    b:=localPoolPlan(t,sensoringest.Health,2)
    other:=localPoolPlan(t,sensoringest.Conntrack,1)
    if a.SegmentUUID!=b.SegmentUUID||a.SegmentUUID==other.SegmentUUID{t.Fatal("fixture segment contract")}
    var closed,firstCommitted atomic.Int64
    firstStarted:=make(chan struct{})
    releaseFirst:=make(chan struct{})
    unrelatedCommitted:=make(chan struct{})
    metrics,err:=runLocalBulkPool(ctx,LocalPoolOptions{MinWorkers:2,MaxWorkers:2,QueuePerFamily:4},limits,
        func(context.Context)(localBulkCommitter,error){
            return &testBulkCommitter{closed:&closed,commit:func(c context.Context,g *localBulkGroup)(localBulkCommitResult,error){
                for _,p:=range g.plans{
                    switch p.BatchUUID{
                    case a.BatchUUID:
                        close(firstStarted)
                        select{case <-releaseFirst:case <-c.Done():return localBulkCommitResult{},c.Err()}
                        firstCommitted.Store(1)
                    case b.BatchUUID:
                        if firstCommitted.Load()!=1{return localBulkCommitResult{},errors.New("same segment dispatched before registration commit")}
                    case other.BatchUUID:
                        close(unrelatedCommitted)
                    }
                }
                return localBulkCommitResult{NewBatches:int64(len(g.plans)),NewRecords:int64(g.records),CopyCalls:1},nil
            }},nil
        },func(c context.Context,emit func(sensorsor.BatchSQL)error,_ func()int)error{
            if err:=emit(a);err!=nil{return err}
            select{case <-firstStarted:case <-time.After(2*time.Second):return errors.New("initial partial stalled");case <-c.Done():return c.Err()}
            if err:=emit(b);err!=nil{return err}
            if err:=emit(other);err!=nil{return err}
            // Source still open; an unrelated segment must use the
            // second worker well before the five-second max group age.
            select{case <-unrelatedCommitted:case <-time.After(2*time.Second):return errors.New("idle SQL slot starved behind registration");case <-c.Done():return c.Err()}
            close(releaseFirst)
            return nil
        })
    if err!=nil{t.Fatal(err)}
    if metrics.Families["health"].CommittedRecords!=2||metrics.Families["conntrack"].CommittedRecords!=1||closed.Load()!=2{
        t.Fatalf("continuous drain mismatch: %+v",metrics)
    }
}
