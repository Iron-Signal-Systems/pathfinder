package sensorc1

import (
 "context"
 "errors"
 "sync"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/jackc/pgx/v5"
 "github.com/jackc/pgx/v5/pgconn"
)

// Release claims are local scheduling ownership, not authorization. The
// transactional SQL generation lease and exact ledger checks remain final.
type nativeReleaseClaims struct{
 mu sync.Mutex
 owned map[int]bool
 progress slotLabReclaimProgress
}
func(s *nativeReleaseClaims)claim(slot int)bool{
 s.mu.Lock();defer s.mu.Unlock()
 if s.owned==nil{s.owned=make(map[int]bool)}
 if s.owned[slot]{return false}
 s.owned[slot]=true
 return true
}
func(s *nativeReleaseClaims)finish(slot int,records int64,deferred bool){
 s.mu.Lock();defer s.mu.Unlock()
 delete(s.owned,slot)
 if records>0{s.progress.Slots++;s.progress.Records+=records}
 if deferred{s.progress.Deferred++}
}
func(s *nativeReleaseClaims)take()slotLabReclaimProgress{
 s.mu.Lock();defer s.mu.Unlock()
 p:=s.progress;s.progress=slotLabReclaimProgress{};return p
}

type nativeReleaseWorker struct{
 a *relationalAReclaimer
 open reclaimConnectionFactory
}
func(w *nativeReleaseWorker)close(){closeReclaimConnection(w.a);w.a=nil}
func(w *nativeReleaseWorker)process(context.Context,string,sensoringest.ReadyReceipt)(bool,error){
 return false,errors.New("native release requires a slot generation")
}
func(w *nativeReleaseWorker)release(ctx context.Context,slot int,gen int64)(int64,bool,error){
 if w.a!=nil&&w.a.conn.IsClosed(){w.close()}
 if w.a==nil{
  a,e:=w.open(ctx);if e!=nil{return 0,false,e}
  if !a.slotLedger{closeReclaimConnection(a);return 0,false,errors.New("native release requires slot ledger")}
  w.a=a
 }
 return tryReleaseNativeSlot(ctx,w.a.conn,slot,gen)
}
type nativeReleasePool struct{
 pool *livePool
 claims nativeReleaseClaims
 timeout time.Duration
}
func newNativeReleasePool(ctx context.Context,minWorkers,maxWorkers int,timeout time.Duration,open reclaimConnectionFactory)*nativeReleasePool{
 p:=&nativeReleasePool{timeout:timeout}
 p.pool=newRetainedLivePool(ctx,minWorkers,maxWorkers,&nativeReleaseWorker{open:open},func(context.Context)(liveWorker,error){
  return &nativeReleaseWorker{open:open},nil
 },"reclaim")
 return p
}
func(p *nativeReleasePool)submit(slot int,gen int64)error{
 if !p.claims.claim(slot){return nil}
 job:=func(worker liveWorker){
  var n int64;var deferred bool
  defer func(){p.claims.finish(slot,n,deferred)}()
  w,ok:=worker.(*nativeReleaseWorker);if !ok{p.pool.cancel(errors.New("invalid native release worker"));return}
  task,cancel:=context.WithTimeout(p.pool.ctx,p.timeout);defer cancel()
  records,released,e:=w.release(task,slot,gen)
  if e!=nil{
   if p.pool.ctx.Err()!=nil{return}
   if reclaimRetryable(e,errors.Is(task.Err(),context.DeadlineExceeded)){
    // Commit ambiguity is resolved by durable generation on rediscovery.
    w.close();deferred=true;return
   }
   p.pool.cancel(e);return
  }
  if released{n=records;p.pool.records.Add(records);p.pool.units.Add(1)}else{deferred=true}
 }
 select{
 case <-p.pool.ctx.Done():p.claims.finish(slot,0,false);return context.Cause(p.pool.ctx)
 case p.pool.jobs<-job:return nil
 }
}
func(p *nativeReleasePool)take()slotLabReclaimProgress{return p.claims.take()}

// Busy generations must not hold the controller or unrelated release
// workers. A stale discovery after a successful release is harmless only
// when the authoritative generation has strictly advanced.
func tryReleaseNativeSlot(ctx context.Context,conn *pgx.Conn,slot int,generation int64)(int64,bool,error){
 tx,e:=conn.Begin(ctx);if e!=nil{return 0,false,e}
 defer tx.Rollback(context.Background())
 var available bool
 if e=tx.QueryRow(ctx,"SELECT pg_try_advisory_xact_lock(731942,$1)",slot).Scan(&available);e!=nil{return 0,false,e}
 if !available{return 0,false,nil}
 if _,e=tx.Exec(ctx,"SET LOCAL lock_timeout='250ms'");e!=nil{return 0,false,e}
 var actual int64;var state string
 if e=tx.QueryRow(ctx,"SELECT generation,state FROM pathfinder_slot_lab.slot WHERE id=$1",slot).Scan(&actual,&state);e!=nil{return 0,false,e}
 if actual>generation{return 0,false,nil}
 if actual!=generation||state!="sealed"{return 0,false,errors.New("invalid native release generation")}
 var n int64
 if e=tx.QueryRow(ctx,"SELECT pathfinder_slot_lab.reclaim($1,$2)",slot,generation).Scan(&n);e!=nil{
  var sql *pgconn.PgError
  if errors.As(e,&sql)&&sql.Code=="55P03"{return 0,false,nil}
  return 0,false,e
 }
 if n<1{return 0,false,errors.New("invalid native reclaimed count")}
 if e=tx.Commit(ctx);e!=nil{return 0,false,e}
 return n,true,nil
}
