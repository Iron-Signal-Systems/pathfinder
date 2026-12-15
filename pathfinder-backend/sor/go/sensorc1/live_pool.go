package sensorc1

import (
 "context"
 "time"
 "sync/atomic"

)

// A and B instantiate separate pools. Each worker owns one SQL connection
// and processes a complete batch; neither side shares dispatch or feedback.
func liveWorkerBounds(o LiveOptions)(int,int,bool){
 if o.MinWorkers==0&&o.MaxWorkers==0{
  return o.Workers,o.Workers,o.Workers>=1&&o.Workers<=16
 }
 return o.MinWorkers,o.MaxWorkers,o.Workers==0&&o.MinWorkers>=1&&o.MaxWorkers<=16&&o.MinWorkers<=o.MaxWorkers
}
type livePool struct{
 ctx context.Context
 cancel context.CancelCauseFunc
 jobs chan func(liveWorker)
 initial chan liveWorker
 group *localAdaptiveGroup
 records,units atomic.Int64
}
func newLivePool(parent context.Context,minWorkers,maxWorkers int,first liveWorker,open func(context.Context)(liveWorker,error),side string)*livePool{
 return newLivePoolMode(parent,minWorkers,maxWorkers,first,open,side,false)
}

// Retained originals commit at irregular intervals; completed transaction
// counts are not a reliable short-interval growth signal. Keep the host CPU
// guard, worker ceiling and sustained queue-pressure checks, but pace growth
// independently of the whole-original completion counter.
func newRetainedLivePool(parent context.Context,minWorkers,maxWorkers int,first liveWorker,open func(context.Context)(liveWorker,error),side string)*livePool{
 return newLivePoolMode(parent,minWorkers,maxWorkers,first,open,side,true)
}
func newLivePoolMode(parent context.Context,minWorkers,maxWorkers int,first liveWorker,open func(context.Context)(liveWorker,error),side string,retained bool)*livePool{
 ctx,cancel:=context.WithCancelCause(parent)
 p:=&livePool{ctx:ctx,cancel:cancel,jobs:make(chan func(liveWorker),maxWorkers),initial:make(chan liveWorker,1)}
 p.initial<-first
 var feedback localBulkSQLFeedback
 var retainedFeedback retainedQueueFeedback
 growth:=localAdaptiveDefaultGrowthCPU
 if side=="a"{growth=localUnifiedAGrowthCPU}
 phase:=-1
 if retained{growth=retainedGrowthCPU;phase=retainedAdjustmentPhase(side)}
 p.group=newLocalAdaptiveGroupMode(ctx,minWorkers,maxWorkers,func()int{return len(p.jobs)},func(retire <-chan struct{},busy func(bool)){
  var w liveWorker
  select{case w=<-p.initial:default:
   var e error
   w,e=open(ctx)
   if e!=nil{p.cancel(e);return}
  }
  defer w.close()
  for{
   if ctx.Err()!=nil||localRetired(retire){return}
   select{
   case <-ctx.Done():return
   case <-retire:return
   case job:=<-p.jobs:
    busy(true);job(w);busy(false)
   }
  }
 },localHostCPU,func(now time.Time,workers,busy,pending int,headroom bool)(bool,bool){
  if retained{return retainedFeedback.observe(now,workers,busy,pending,headroom)}
  return feedback.observeWithHeadroom(now,workers,busy,pending,p.records.Load(),p.units.Load(),headroom)
 },growth,phase)
 return p
}
func(p *livePool)close(){
 p.cancel(context.Canceled)
 p.group.drain()
 // If canceled before the controller started any worker, reclaim the
 // startup connection here instead of leaking it.
 select{case w:=<-p.initial:w.close();default:}
}

// Only a sustained shortage of available workers with known CPU headroom
// admits another worker. One growth probe per second, no completion veto.
// The outer controller enforces the configured ceiling and idle retirement.
type retainedQueueFeedback struct{next time.Time}
func(f *retainedQueueFeedback)observe(now time.Time,workers,busy,pending int,headroom bool)(bool,bool){
 if !headroom||workers<1||pending<=workers-busy{f.next=time.Time{};return false,false}
 if f.next.IsZero(){f.next=now.Add(time.Second);return false,false}
 if now.Before(f.next){return false,false}
 f.next=now.Add(time.Second)
 return true,false
}
