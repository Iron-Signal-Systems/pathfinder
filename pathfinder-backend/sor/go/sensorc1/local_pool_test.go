package sensorc1

import (
    "context"
    "errors"
    "fmt"
    "sync/atomic"
    "testing"
    "time"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
)

type localTestWorker struct{
    commit func(context.Context,sensorsor.BatchSQL)(LocalCommitResult,error)
    closes *atomic.Int64
}
func(w *localTestWorker)Commit(c context.Context,b sensorsor.BatchSQL)(LocalCommitResult,error){return w.commit(c,b)}
func(w *localTestWorker)Close(context.Context)error{w.closes.Add(1);return nil}

func localPoolPlan(t *testing.T,stream sensoringest.Stream,n int)sensorsor.BatchSQL{
    t.Helper()
    o:=originalFor(stream)
    o.Input.WireBatchID=fmt.Sprintf("pool-%s-%d",stream,n)
    o.Input.BatchUUID=sensorsor.ID("frozen-import-batch-v1",sensorUUID,string(stream),o.Input.WireBatchID)
    p,err:=Prepare(o.Input);if err!=nil{t.Fatal(err)}
    b,err:=BuildSoRBatch(p,o);if err!=nil{t.Fatal(err)}
    return b
}

func TestLocalPoolFourFamiliesDrainAndScale(t *testing.T){
    ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
    var opened,closed,active,peak atomic.Int64
    gate:=make(chan struct{})
    factory:=func(context.Context)(LocalCommitWorker,error){
        opened.Add(1)
        return &localTestWorker{closes:&closed,commit:func(c context.Context,b sensorsor.BatchSQL)(LocalCommitResult,error){
            n:=active.Add(1)
            defer active.Add(-1)
            for old:=peak.Load();n>old;old=peak.Load(){if peak.CompareAndSwap(old,n){break}}
            if n>=3{select{case gate<-struct{}{}:default:}}
            select{case <-c.Done():return LocalCommitResult{},c.Err();case <-time.After(15*time.Millisecond):}
            return LocalCommitResult{SourceRows:int64(b.Evidence.Count),EvidenceRows:int64(b.Evidence.Count),CopyCalls:1},nil
        }},nil
    }
    plans:=make([]sensorsor.BatchSQL,0,48)
    for n:=0;n<12;n++{
        for _,stream:=range []sensoringest.Stream{sensoringest.Observations,sensoringest.Conntrack,sensoringest.Identity,sensoringest.Health}{
            plans=append(plans,localPoolPlan(t,stream,n))
        }
    }
    metrics,err:=RunLocalPool(ctx,LocalPoolOptions{MinWorkers:1,MaxWorkers:4,QueuePerFamily:2},factory,
        func(c context.Context,emit func(sensorsor.BatchSQL)error)error{
            for _,b:=range plans{if err:=emit(b);err!=nil{return err}}
            return nil
        })
    if err!=nil{t.Fatal(err)}
    if metrics.PeakWorkers<3||metrics.PeakWorkers>4||peak.Load()<2||opened.Load()!=closed.Load(){
        t.Fatalf("worker bounds/lifetime: %+v active peak=%d opened=%d closed=%d",metrics,peak.Load(),opened.Load(),closed.Load())
    }
    for _,name:=range localFamilyNames{
        m:=metrics.Families[name]
        if m.AdmittedRecords!=12||m.CommittedRecords!=12||m.CopyCalls!=12||m.PeakQueued>2{
            t.Fatalf("family %s: %+v",name,m)
        }
    }
}

func TestLocalPoolFailureCancelsAdmissionAndClosesWorkers(t *testing.T){
    ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
    var closed atomic.Int64
    injected:=errors.New("injected SQL failure")
    b:=localPoolPlan(t,sensoringest.Health,1)
    m,err:=RunLocalPool(ctx,LocalPoolOptions{MinWorkers:1,MaxWorkers:2,QueuePerFamily:1},
        func(context.Context)(LocalCommitWorker,error){
            return &localTestWorker{closes:&closed,commit:func(context.Context,sensorsor.BatchSQL)(LocalCommitResult,error){
                return LocalCommitResult{},injected
            }},nil
        },func(c context.Context,emit func(sensorsor.BatchSQL)error)error{
            for i:=0;i<100;i++{if err:=emit(b);err!=nil{return err}}
            return nil
        })
    if !errors.Is(err,injected){t.Fatalf("original SQL failure lost: %v",err)}
    if m.Families["health"].CommittedRecords!=0||int64(m.WorkersOpened)!=closed.Load(){
        t.Fatalf("false commit or leaked workers: %+v",m)
    }
}

func TestLocalPoolReplayNotCountedAsNewThroughput(t *testing.T){
    b:=localPoolPlan(t,sensoringest.Identity,1)
    var closed atomic.Int64
    m,err:=RunLocalPool(context.Background(),LocalPoolOptions{MinWorkers:1,MaxWorkers:1,QueuePerFamily:1},
        func(context.Context)(LocalCommitWorker,error){
            return &localTestWorker{closes:&closed,commit:func(context.Context,sensorsor.BatchSQL)(LocalCommitResult,error){
                return LocalCommitResult{AlreadyCommitted:true,SourceRows:1},nil
            }},nil
        },func(c context.Context,emit func(sensorsor.BatchSQL)error)error{return emit(b)})
    if err!=nil{t.Fatal(err)}
    if f:=m.Families["identity"];f.ReplayedRecords!=1||f.CommittedRecords!=0||f.CopyCalls!=0{
        t.Fatalf("replay inflated new throughput: %+v",f)
    }
}

func TestLocalPoolReportsBlockedAdmissionAndReleasesDemand(t *testing.T){
    for _,cancelAdmission:=range []bool{false,true}{
        t.Run(fmt.Sprint(cancelAdmission),func(t *testing.T){
            ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second)
            defer cancel()
            p:=&localPool{ctx:ctx,cancel:cancel,metrics:LocalPoolMetrics{Families:map[string]LocalFamilyMetrics{}}}
            i:=localFamilyIndex("health")
            p.queues[i]=make(chan sensorsor.BatchSQL,1)
            a:=localPoolPlan(t,sensoringest.Health,1)
            b:=localPoolPlan(t,sensoringest.Health,2)
            if err:=p.admit(a);err!=nil{t.Fatal(err)}
            done:=make(chan error,1)
            go func(){done<-p.admit(b)}()
            deadline:=time.Now().Add(time.Second)
            for p.blocked.Load()!=1&&time.Now().Before(deadline){time.Sleep(time.Millisecond)}
            if p.blocked.Load()!=1||p.peakBlocked.Load()!=1{
                cancel();<-done;t.Fatal("full queue did not publish blocked demand")
            }
            if cancelAdmission{
                cancel()
                if err:=<-done;!errors.Is(err,context.Canceled){t.Fatalf("expected cancellation: %v",err)}
                if p.metrics.Families["health"].AdmittedBatches!=1{t.Fatal("cancelled admission counted")}
            }else{
                <-p.queues[i]
                if err:=<-done;err!=nil{t.Fatal(err)}
                m:=p.metrics.Families["health"]
                if m.AdmittedBatches!=2||m.BlockedAdmissions!=1||m.BlockedAdmissionTime<=0||len(p.queues[i])!=1{
                    t.Fatalf("incorrect blocked admission metrics: %+v",m)
                }
            }
            if p.blocked.Load()!=0{t.Fatal("blocked demand leaked")}
        })
    }
}
