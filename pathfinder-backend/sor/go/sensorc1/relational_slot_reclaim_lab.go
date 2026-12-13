package sensorc1

import (
 "context"
 "errors"
 "fmt"
 "os"
 "strings"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "github.com/jackc/pgx/v5"
 "github.com/jackc/pgx/v5/pgconn"
)

// Candidate slot authorization uses the same exact receiver receipt,
// independent B proof, C publication and committed SQL conservation as
// the deployed reclaimer. Still restricted to the disposable candidate.
// The caller must hold the original and slot generation through commit.
func authorizeSlotLab(ctx context.Context,tx pgx.Tx,opts relationalDispatchOptions,key string,sensor LiveSensor,slot int,generation int64)error{
 if e:=sensoringest.CheckCorrelationPublicationRoots(opts.ReadyRoot,opts.BRoot,opts.CRoot,opts.Contract);e!=nil{return e}
 meta,e:=readReclaimReceipt(opts.ReadyRoot,key);if e!=nil{return e}
 if meta.SensorID!=sensor.SensorID||!safeID.MatchString(sensor.SensorID)||!uuidPattern.MatchString(sensor.SensorUUID){return errors.New("slot receipt identity mismatch")}
 b,e:=sensoringest.ReadCorrelationVerificationProof(opts.BRoot,key,meta);if e!=nil{return e}
 c,e:=sensoringest.ReadCorrelationCompletion(opts.CRoot,key,meta,opts.Contract);if e!=nil{return e}
 pin:=strings.TrimSuffix(string(b),"\n")
 id:=sensorsor.ID("receiver-live-batch-v1",sensor.SensorUUID,string(meta.Stream),meta.BatchID)
 if e=lockBulkOriginals(ctx,tx,[]sensorsor.BatchSQL{{SensorUUID:sensor.SensorUUID,Stream:string(meta.Stream),WireBatchID:meta.BatchID,BatchUUID:id}});e!=nil{return e}
 d,e:=readCommittedDisposition(ctx,tx,meta,key,opts.Contract,sensor,pin,id);if e!=nil{return e}
 if d!=c.CorrelationDisposition{return errors.New("slot C proof differs from durable SQL")}
 _,e=tx.Exec(ctx,"SELECT pathfinder_slot_lab.authorize($1::uuid,$2,$3,$4)",id,slot,generation,pin)
 return e
}


// Bounded native reclamation pass. No source payload reads or row deletes.
// One controller owns the pass; authorization and slot release are
// separate transactions, so the release lease is not acquired while
// holding member authorization locks. No service activation yet.
type slotLabReclaimProgress struct{Examined,Authorized,Deferred,Slots,Records int64}
type slotLabReclaimCursor struct{At time.Time;Batch string}
func reclaimSlotLabPass(ctx context.Context,conn *pgx.Conn,o LiveOptions,opts relationalDispatchOptions,limit int)(slotLabReclaimProgress,error){
 return reclaimSlotLabPage(ctx,conn,o,opts,&slotLabReclaimCursor{},limit)
}
// Retain the cursor across passes. Missing proof on an early page
// cannot prevent later committed originals from being considered.
// The durable authorization ledger remains the restart checkpoint.
func reclaimSlotLabPage(ctx context.Context,conn *pgx.Conn,o LiveOptions,opts relationalDispatchOptions,cursor *slotLabReclaimCursor,limit int)(p slotLabReclaimProgress,err error){
 if ctx==nil||conn==nil||cursor==nil||limit<1||limit>10000||!o.validRoster(){return p,errors.New("invalid native reclaim pass")}
 at,batch:=cursor.At,cursor.Batch
 if at.IsZero(){at=time.Unix(0,0).UTC();batch="00000000-0000-0000-0000-000000000000"}
 if !uuidPattern.MatchString(batch){return p,errors.New("invalid native reclaim cursor")}
 if e:=sensoringest.CheckCorrelationPublicationRoots(opts.ReadyRoot,opts.BRoot,opts.CRoot,opts.Contract);e!=nil{return p,e}
 type item struct{slot int;gen int64;uuid,stream,wire,ref,batch string;at time.Time}
 rows,e:=conn.Query(ctx,`SELECT m.slot_id,m.generation,b.sensor_id::text,b.stream,b.wire_batch_id,b.custody_reference,m.batch_id::text,c.committed_at
 FROM pathfinder_slot_lab.member m JOIN pathfinder.sensor_batch b USING(batch_id)
 JOIN pathfinder_c_retained.batch_completion c USING(batch_id)
 WHERE m.native AND m.authorized_at IS NULL AND m.reclaimed_at IS NULL
 AND (c.committed_at,m.batch_id)>($1::timestamptz,$2::uuid)
 ORDER BY c.committed_at,m.batch_id LIMIT $3`,at,batch,limit);if e!=nil{return p,e}
 var items []item
 for rows.Next(){var i item;if e=rows.Scan(&i.slot,&i.gen,&i.uuid,&i.stream,&i.wire,&i.ref,&i.batch,&i.at);e!=nil{rows.Close();return p,e};items=append(items,i)}
 e=rows.Err();rows.Close();if e!=nil{return p,e}
 for _,i:=range items{
  p.Examined++
  var sensor LiveSensor;found:=false
  for _,s:=range o.roster(){if s.SensorUUID==i.uuid{sensor=s;found=true;break}}
  if !found{return p,errors.New("unregistered slot reclaim sensor")}
  key,e:=sensoringest.ReadyKey(sensor.SensorID,sensoringest.Stream(i.stream),i.wire);if e!=nil{return p,e}
  if receiverBatchReference(key)!=i.ref{return p,errors.New("slot reclaim custody reference mismatch")}
  // Missing C publication is normal until its publisher completes.
  meta,e:=readReclaimReceipt(opts.ReadyRoot,key);if e!=nil{return p,e}
  if _,e=sensoringest.ReadCorrelationCompletion(opts.CRoot,key,meta,opts.Contract);e!=nil{
   if errors.Is(e,os.ErrNotExist){p.Deferred++;*cursor=slotLabReclaimCursor{At:i.at,Batch:i.batch};continue};return p,e
  }
  tx,e:=conn.Begin(ctx);if e!=nil{return p,e}
  e=authorizeSlotLab(ctx,tx,opts,key,sensor,i.slot,i.gen)
  if e==nil{e=tx.Commit(ctx)}else{_ = tx.Rollback(context.Background())}
  if e!=nil{return p,e};p.Authorized++;*cursor=slotLabReclaimCursor{At:i.at,Batch:i.batch}
 }
 if len(items)<limit{*cursor=slotLabReclaimCursor{}}
 rows,e=conn.Query(ctx,`SELECT s.id,s.generation FROM pathfinder_slot_lab.slot s
 WHERE s.state='sealed' AND EXISTS(SELECT 1 FROM pathfinder_slot_lab.member m WHERE m.slot_id=s.id AND m.generation=s.generation AND m.native)
 AND NOT EXISTS(SELECT 1 FROM pathfinder_slot_lab.member m WHERE m.slot_id=s.id AND m.generation=s.generation AND (NOT m.native OR m.authorized_at IS NULL OR m.reclaimed_at IS NOT NULL))
 ORDER BY s.id LIMIT $1`,limit);if e!=nil{return p,e}
 var slots []item
 for rows.Next(){var i item;if e=rows.Scan(&i.slot,&i.gen);e!=nil{rows.Close();return p,e};slots=append(slots,i)}
 e=rows.Err();rows.Close();if e!=nil{return p,e}
 for _,i:=range slots{
  n,released,e:=tryReleaseNativeSlot(ctx,conn,i.slot,i.gen)
  if e!=nil{return p,e}
  if !released{continue}
  p.Slots++;p.Records+=n
 }
 return p,nil
}

// One busy generation must not stall unrelated sealed generations.
// Acquire the exact existing generation lease without waiting, then call
// the unchanged SQL release function inside the same transaction. A
// short table-lock timeout also defers an externally blocked TRUNCATE.
// All count, identity and authorization checks remain in that function.
// Only lock contention is deferred; SQL/proof errors remain fatal.
func tryReleaseNativeSlot(ctx context.Context,conn *pgx.Conn,slot int,generation int64)(int64,bool,error){
 tx,e:=conn.Begin(ctx);if e!=nil{return 0,false,e}
 defer tx.Rollback(context.Background())
 var available bool
 if e=tx.QueryRow(ctx,"SELECT pg_try_advisory_xact_lock(731942,$1)",slot).Scan(&available);e!=nil{return 0,false,e}
 if !available{return 0,false,nil}
 if _,e=tx.Exec(ctx,"SET LOCAL lock_timeout='250ms'");e!=nil{return 0,false,e}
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

// The retained reclamation service has one native controller, with no
// legacy page, worker pool or row deletion in its runtime call graph.
// All authorizations and releases retain their existing proof gates.
func runNativeSlotReclaim(ctx context.Context,o LiveOptions,opts relationalDispatchOptions,limit int,timeout time.Duration,open reclaimConnectionFactory,report func(slotLabReclaimProgress))error{
 if ctx==nil||open==nil||o.Side!="reclaim"||!o.validRoster()||limit<1||limit>10000||timeout<=0||timeout>5*time.Minute||o.PollInterval<time.Second||o.PollInterval>time.Minute{return errors.New("invalid native reclamation scheduler")}
 if e:=sensoringest.CheckCorrelationPublicationRoots(opts.ReadyRoot,opts.BRoot,opts.CRoot,opts.Contract);e!=nil{return e}
 var worker *relationalAReclaimer
 defer func(){closeReclaimConnection(worker)}()
 cursor:=slotLabReclaimCursor{}
 // Authorization is small metadata work, not a row deletion page.
 // Do not throttle it to the legacy page size of 16.
 if limit<128{limit=128}
 for ctx.Err()==nil{
  task,cancel:=context.WithTimeout(ctx,timeout)
  var e error
  if worker==nil{worker,e=open(task)}
  var p slotLabReclaimProgress
  if e==nil{
   if !worker.slotLedger{e=errors.New("native reclamation requires slot ledger")}else{
    e=manageNativeSlots(task,worker.conn,0,0)
    if e==nil{p,e=reclaimSlotLabPage(task,worker.conn,o,opts,&cursor,limit)}
   }
  }
  deadline:=errors.Is(task.Err(),context.DeadlineExceeded);cancel()
  if e!=nil{
   if ctx.Err()!=nil{return nil}
   if !reclaimRetryable(e,deadline){return e}
   closeReclaimConnection(worker);worker=nil;cursor=slotLabReclaimCursor{}
   fmt.Println("PATHFINDER_RETAINED_SLOT_RECLAIM retry=true")
  }else{
   if p.Examined>0||p.Slots>0{fmt.Printf("PATHFINDER_RETAINED_SLOT_RECLAIM examined=%d authorized=%d deferred=%d slots=%d records=%d\n",p.Examined,p.Authorized,p.Deferred,p.Slots,p.Records)}
   if report!=nil{report(p)}
   if p.Examined==int64(limit)&&p.Authorized>0{continue}
  }
  timer:=time.NewTimer(o.PollInterval)
  select{case <-ctx.Done():timer.Stop();return nil;case <-timer.C:}
 }
 return nil
}
