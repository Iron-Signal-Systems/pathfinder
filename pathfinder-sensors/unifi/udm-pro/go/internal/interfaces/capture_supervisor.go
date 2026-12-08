package interfaces

import (
 "context"
 "errors"
 "fmt"
 "sort"
 "time"
)

// SupervisorConfig controls resource limits and inventory refresh. StopTimeout
// bounds shutdown waiting and marks a retiring worker overdue during operation.
type SupervisorConfig struct{
 PollInterval time.Duration
 StopTimeout time.Duration
 MaxWorkers int
}

type WorkerEvent struct{
 At time.Time
 State string
 Worker WorkerSpec
 Detail string
}

type InventoryFunc func()([]CaptureLink,error)
// WorkerFunc owns a single capture socket and must release all resources
// before returning. Cancellation is a request, not proof of retirement.
type WorkerFunc func(context.Context,WorkerSpec)error

type workerHandle struct{
 spec WorkerSpec
 cancel context.CancelFunc
 done chan error
 retiringAt time.Time
 overdue bool
}
type supervisor struct{
 config SupervisorConfig
 inventory InventoryFunc
 run WorkerFunc
 report func(WorkerEvent)
 workers map[int]*workerHandle
}

func(c SupervisorConfig)validate()error{
 if c.PollInterval<100*time.Millisecond||c.PollInterval>time.Hour||c.StopTimeout<time.Second||c.StopTimeout>time.Minute||c.MaxWorkers<1||c.MaxWorkers>4096{return errors.New("invalid capture supervisor configuration")}
 return nil
}

// SuperviseEthernet runs one bounded worker per eligible interface. A worker
// failure does not terminate peers. Inventory failures retain existing workers
// but report unknown coverage. Retiring workers occupy slots until they exit.
func SuperviseEthernet(ctx context.Context,c SupervisorConfig,inventory InventoryFunc,run WorkerFunc,report func(WorkerEvent))error{
 if err:=c.validate();err!=nil{return err}
 if inventory==nil||run==nil||report==nil{return errors.New("missing capture supervisor function")}
 s:=supervisor{config:c,inventory:inventory,run:run,report:report,workers:make(map[int]*workerHandle)}
 timer:=time.NewTimer(c.PollInterval)
 defer timer.Stop()
 for ctx.Err()==nil{
  s.step(ctx)
  select{
  case <-ctx.Done():
  case <-timer.C:timer.Reset(c.PollInterval)
  }
 }
 return s.shutdown()
}
func(s *supervisor)event(state string,w WorkerSpec,detail string){
 s.report(WorkerEvent{At:time.Now().UTC(),State:state,Worker:w,Detail:detail})
}
func(s *supervisor)ordered()[]int{
 ids:=make([]int,0,len(s.workers))
 for id:=range s.workers{ids=append(ids,id)}
 sort.Ints(ids)
 return ids
}
func(s *supervisor)reap(now time.Time){
 for _,id:=range s.ordered(){
  w:=s.workers[id]
  select{
  case err:=<-w.done:
   w.cancel()
   delete(s.workers,id)
   if err!=nil&&!errors.Is(err,context.Canceled){
    s.event("worker_failed",w.spec,err.Error())
   }else if w.retiringAt.IsZero(){
    s.event("worker_exited",w.spec,"unexpected return")
   }else{s.event("worker_retired",w.spec,"")}
  default:
   if !w.retiringAt.IsZero()&&!w.overdue&&now.Sub(w.retiringAt)>=s.config.StopTimeout{
    w.overdue=true
    s.event("retirement_overdue",w.spec,"capture worker has not exited; replacement blocked")
   }
  }
 }
}
func(s *supervisor)retire(w *workerHandle,now time.Time){
 if !w.retiringAt.IsZero(){return}
 w.retiringAt=now
 w.cancel()
 s.event("retirement_requested",w.spec,"")
}
func(s *supervisor)step(ctx context.Context){
 now:=time.Now()
 s.reap(now)
 links,err:=s.inventory()
 if err!=nil{s.event("inventory_unavailable",WorkerSpec{},err.Error());return}
 // Compute the full desired set before applying the configured worker
 // ceiling. Obsolete workers must still retire under resource pressure.
 plan,err:=ReconcileEthernetWorkers(nil,links,4096)
 if err!=nil{s.event("inventory_unavailable",WorkerSpec{},err.Error());return}
 desired:=make(map[int]WorkerSpec,len(plan.Start))
 for _,spec:=range plan.Start{desired[spec.Index]=spec}
 if len(desired)>s.config.MaxWorkers{
  s.event("worker_limit",WorkerSpec{},fmt.Sprintf("eligible=%d limit=%d; coverage incomplete",len(desired),s.config.MaxWorkers))
 }
 for _,id:=range s.ordered(){
  w:=s.workers[id]
  if spec,ok:=desired[id];!ok||spec!=w.spec{s.retire(w,now)}
 }
 s.reap(time.Now())
 blockedNames:=make(map[string]bool,len(s.workers))
 for _,w:=range s.workers{blockedNames[w.spec.Name]=true}
 for _,spec:=range plan.Start{
  if ctx.Err()!=nil{return}
  if _,exists:=s.workers[spec.Index];exists||blockedNames[spec.Name]{continue}
  if len(s.workers)>=s.config.MaxWorkers{break}
  child,cancel:=context.WithCancel(ctx)
  w:=&workerHandle{spec:spec,cancel:cancel,done:make(chan error,1)}
  s.workers[spec.Index]=w
  blockedNames[spec.Name]=true
  // Starting means scheduled, not that the socket is ready.
  s.event("worker_start_requested",spec,"")
  go func(w *workerHandle,child context.Context){w.done<-s.run(child,w.spec)}(w,child)
 }
}
func(s *supervisor)shutdown()error{
 now:=time.Now()
 for _,id:=range s.ordered(){s.retire(s.workers[id],now)}
 timeout:=time.NewTimer(s.config.StopTimeout)
 defer timeout.Stop()
 tick:=time.NewTicker(10*time.Millisecond)
 defer tick.Stop()
 for len(s.workers)>0{
  s.reap(time.Now())
  if len(s.workers)==0{return nil}
  select{
  case <-tick.C:
  case <-timeout.C:
   s.reap(time.Now())
   if len(s.workers)==0{return nil}
   return fmt.Errorf("%d capture workers failed to exit before shutdown deadline",len(s.workers))
  }
 }
 return nil
}
