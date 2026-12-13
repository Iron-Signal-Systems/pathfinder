package sensorc1

import (
 "context"
 "errors"
 "os"
 "strings"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "github.com/jackc/pgx/v5"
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
func reclaimSlotLabPass(ctx context.Context,conn *pgx.Conn,o LiveOptions,opts relationalDispatchOptions,limit int)(p slotLabReclaimProgress,err error){
 if ctx==nil||conn==nil||limit<1||limit>10000||!o.validRoster(){return p,errors.New("invalid native reclaim pass")}
 if e:=sensoringest.CheckCorrelationPublicationRoots(opts.ReadyRoot,opts.BRoot,opts.CRoot,opts.Contract);e!=nil{return p,e}
 type item struct{slot int;gen int64;uuid,stream,wire,ref string}
 rows,e:=conn.Query(ctx,`SELECT m.slot_id,m.generation,b.sensor_id::text,b.stream,b.wire_batch_id,b.custody_reference
 FROM pathfinder_slot_lab.member m JOIN pathfinder.sensor_batch b USING(batch_id)
 JOIN pathfinder_c_retained.batch_completion c USING(batch_id)
 WHERE m.native AND m.authorized_at IS NULL AND m.reclaimed_at IS NULL
 ORDER BY c.committed_at,m.batch_id LIMIT $1`,limit);if e!=nil{return p,e}
 var items []item
 for rows.Next(){var i item;if e=rows.Scan(&i.slot,&i.gen,&i.uuid,&i.stream,&i.wire,&i.ref);e!=nil{rows.Close();return p,e};items=append(items,i)}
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
   if errors.Is(e,os.ErrNotExist){p.Deferred++;continue};return p,e
  }
  tx,e:=conn.Begin(ctx);if e!=nil{return p,e}
  e=authorizeSlotLab(ctx,tx,opts,key,sensor,i.slot,i.gen)
  if e==nil{e=tx.Commit(ctx)}else{_ = tx.Rollback(context.Background())}
  if e!=nil{return p,e};p.Authorized++
 }
 rows,e=conn.Query(ctx,`SELECT s.id,s.generation FROM pathfinder_slot_lab.slot s
 WHERE s.state='sealed' AND EXISTS(SELECT 1 FROM pathfinder_slot_lab.member m WHERE m.slot_id=s.id AND m.generation=s.generation AND m.native)
 AND NOT EXISTS(SELECT 1 FROM pathfinder_slot_lab.member m WHERE m.slot_id=s.id AND m.generation=s.generation AND (NOT m.native OR m.authorized_at IS NULL OR m.reclaimed_at IS NOT NULL))
 ORDER BY s.id LIMIT $1`,limit);if e!=nil{return p,e}
 var slots []item
 for rows.Next(){var i item;if e=rows.Scan(&i.slot,&i.gen);e!=nil{rows.Close();return p,e};slots=append(slots,i)}
 e=rows.Err();rows.Close();if e!=nil{return p,e}
 for _,i:=range slots{
  var n int64
  if e=conn.QueryRow(ctx,"SELECT pathfinder_slot_lab.reclaim($1,$2)",i.slot,i.gen).Scan(&n);e!=nil{return p,e}
  if n<1{return p,errors.New("invalid native reclaimed count")}
  p.Slots++;p.Records+=n
 }
 return p,nil
}
