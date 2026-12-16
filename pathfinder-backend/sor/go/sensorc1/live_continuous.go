package sensorc1

import(
 "context"
 "sync"
 "time"
)

// In-memory ownership covers only jobs that are queued or executing.
// READY and the existing durable checkpoints remain the sole restart
// authority. No extra durable queue and no duplicate per-original work.
type liveContinuousState struct{
 ownersMu sync.Mutex
 owners map[string]struct{}
 progressMu sync.Mutex
 progress LiveProgress
}

func(s *liveContinuousState)claim(key string)bool{
 s.ownersMu.Lock();defer s.ownersMu.Unlock()
 if s.owners==nil{s.owners=make(map[string]struct{})}
 if _,ok:=s.owners[key];ok{return false}
 s.owners[key]=struct{}{}
 return true
}
func(s *liveContinuousState)owned(key string)bool{
 s.ownersMu.Lock();defer s.ownersMu.Unlock()
 _,ok:=s.owners[key];return ok
}
func(s *liveContinuousState)release(key string){
 s.ownersMu.Lock();defer s.ownersMu.Unlock()
 delete(s.owners,key)
}
func(s *liveContinuousState)take(side string)LiveProgress{
 s.progressMu.Lock();defer s.progressMu.Unlock()
 p:=s.progress
 p.Side=side
 s.progress=LiveProgress{Side:side}
 return p
}

// Scan and dispatch continuously with bounded queue backpressure. A large
// original can occupy its worker without preventing other workers from
// picking up newly arrived or newly eligible originals. Short discovery
// polls are independent of the configured proof cleanup interval.
func runRetainedContinuousLoop(ctx context.Context,o LiveOptions,pool *livePool,afterScan ...func()error)error{
 discovery:=liveDiscovery{}
 state:=liveContinuousState{}
 for{
  if ctx.Err()!=nil{return nil}
  if pool.ctx.Err()!=nil{return context.Cause(pool.ctx)}
  keys,full:=discovery.next(o.Directory,time.Now())
  if full{
   if e:=pruneRetiredCheckpoints(o);e!=nil{return e}
  }
  progress,e:=scanRetainedReady(o,pool,keys,full,&state)
  // A completion can occur between scans. Retain the deferred flag until
  // an authoritative scan has retried it, and always reconcile periodically.
  discovery.deferred=progress.Deferred>progress.RetentionBlocked
  if o.Report!=nil{o.Report(progress)}
  if e!=nil{if ctx.Err()!=nil{return nil};return e}
  for _,after:=range afterScan{
   if e=after();e!=nil{if ctx.Err()!=nil{return nil};return e}
  }
  timer:=time.NewTimer(time.Second)
  select{
  case <-pool.ctx.Done():
   timer.Stop()
   if ctx.Err()!=nil{return nil}
   return context.Cause(pool.ctx)
  case <-timer.C:
  }
 }
}
