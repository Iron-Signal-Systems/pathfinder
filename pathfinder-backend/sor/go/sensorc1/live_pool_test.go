package sensorc1

import (
 "context"
 "sync/atomic"
 "testing"
 "time"
)

func TestLiveWorkerBounds(t *testing.T){
 for _,tc:=range []struct{o LiveOptions;valid bool;min,max int}{
  {LiveOptions{Workers:2},true,2,2},
  {LiveOptions{MinWorkers:1,MaxWorkers:16},true,1,16},
  {LiveOptions{MinWorkers:3,MaxWorkers:3},true,3,3},
  {LiveOptions{},false,0,0},
  {LiveOptions{Workers:17},false,0,0},
  {LiveOptions{MinWorkers:0,MaxWorkers:16},false,0,0},
  {LiveOptions{MinWorkers:5,MaxWorkers:4},false,0,0},
  {LiveOptions{MinWorkers:1,MaxWorkers:17},false,0,0},
  {LiveOptions{Workers:2,MinWorkers:1,MaxWorkers:16},false,0,0},
 }{
  lo,hi,ok:=liveWorkerBounds(tc.o)
  if ok!=tc.valid||(ok&&(lo!=tc.min||hi!=tc.max)){t.Fatalf("bounds %+v: %d %d %t",tc.o,lo,hi,ok)}
 }
}


// The native B pool uses one independently opened connection per worker.
// The startup connection is owned by exactly one worker, and cancellation
// must drain every owned connection even while original processing is active.
type retainedPoolLifecycleWorker struct{
 continuousTestWorker
 closes *atomic.Int64
}
func(w *retainedPoolLifecycleWorker)close(){w.closes.Add(1)}

func TestRetainedBPoolConnectionLifecycle(t *testing.T){
 for _,tc:=range []struct{name string;min,max int}{
  {"small-workload",1,16},
  {"fixed-concurrency",3,3},
 }{
  t.Run(tc.name,func(t *testing.T){
   ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
   var opened,closed atomic.Int64
   open:=func(context.Context)(liveWorker,error){
    opened.Add(1)
    return &retainedPoolLifecycleWorker{closes:&closed},nil
   }
   first,e:=open(ctx);if e!=nil{t.Fatal(e)}
   pool:=newRetainedLivePool(ctx,tc.min,tc.max,first,open,"b")
   defer pool.close()
   if cap(pool.jobs)!=tc.max{t.Fatal("wrong queue bound",cap(pool.jobs),tc.max)}
   entered:=make(chan struct{},tc.min)
   // Hold each claimed original until cancellation. A single worker cannot
   // consume two jobs, so reaching the barrier proves independent ownership.
   for i:=0;i<tc.min;i++{
    select{
    case pool.jobs<-func(liveWorker){entered<-struct{}{};<-pool.ctx.Done()}:
    case <-ctx.Done():t.Fatal("could not submit original")
    }
   }
   for i:=0;i<tc.min;i++{
    select{case <-entered:case <-ctx.Done():t.Fatal("workers did not claim originals")}
   }
   if opened.Load()!=int64(tc.min){t.Fatal("unexpected connection growth",opened.Load(),tc.min)}
   pool.cancel(context.Canceled)
   // Deferred pool.close drains the workers before the subtest cleanup assertion.
   t.Cleanup(func(){
    if opened.Load()!=int64(tc.min)||closed.Load()!=opened.Load(){t.Fatalf("connection ownership leaked: opened=%d closed=%d",opened.Load(),closed.Load())}
   })
  })
 }
}
