package sensorc1

import (
 "context"
 "time"
 "sync/atomic"

 "github.com/jackc/pgx/v5"
)

// A and B instantiate separate pools. Each worker owns one SQL connection
// and processes a complete batch; neither side shares dispatch or feedback.
func liveWorkerBounds(o LiveOptions)(int,int,bool){
 if o.MinWorkers==0&&o.MaxWorkers==0{
  return o.Workers,o.Workers,o.Workers>=1&&o.Workers<=16
 }
 return o.MinWorkers,o.MaxWorkers,o.Workers==0&&o.MinWorkers>=1&&o.MaxWorkers<=16&&o.MinWorkers<=o.MaxWorkers
}
func openLiveWorker(ctx context.Context,o LiveOptions)(liveWorker,string,error){
 var w liveWorker
 var query func(context.Context,string,...any)pgx.Row
 if o.Side=="a"{
  a,e:=OpenLocalPGWriter(ctx,o.Socket,o.Role,o.Authorization,o.Relational);if e!=nil{return nil,"",e}
  w=&liveA{a,o};query=a.conn.QueryRow
 }else{
  b,e:=OpenLocalPGVerifier(ctx,o.Socket,o.Role,o.Relational);if e!=nil{return nil,"",e}
  w=&liveB{b,o};query=b.conn.QueryRow
 }
 oid,e:=liveRegister(ctx,o,query)
 if e!=nil{w.close();return nil,"",e}
 return w,oid,nil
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
 ctx,cancel:=context.WithCancelCause(parent)
 p:=&livePool{ctx:ctx,cancel:cancel,jobs:make(chan func(liveWorker),maxWorkers),initial:make(chan liveWorker,1)}
 p.initial<-first
 var feedback localBulkSQLFeedback
 growth:=localAdaptiveDefaultGrowthCPU
 if side=="a"{growth=localUnifiedAGrowthCPU}
 p.group=newLocalAdaptiveGroupWithGrowthCPU(ctx,minWorkers,maxWorkers,func()int{return len(p.jobs)},func(retire <-chan struct{},busy func(bool)){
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
  return feedback.observeWithHeadroom(now,workers,busy,pending,p.records.Load(),p.units.Load(),headroom)
 },growth)
 return p
}
func(p *livePool)close(){
 p.cancel(context.Canceled)
 p.group.drain()
 // If canceled before the controller started any worker, reclaim the
 // startup connection here instead of leaking it.
 select{case w:=<-p.initial:w.close();default:}
}
