package sensorc1

// Per-original direct-table regression helpers. Native reclamation uses
// slot generations and never calls these page/worker fixtures. Keep the
// isolated PostgreSQL proof, replay, reconnect and rejection assertions
// until they can be replaced by equivalent native-path coverage.
import (
 "context"
 "errors"
 "os"
 "strings"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "github.com/jackc/pgx/v5"
)

// This direct-table transaction is a disposable regression fixture only.
type relationalAReclaimResult struct{Removed int64;Replay bool}
// Reclamation requires the actual B and C proof files AND durable SQL
// coverage. A original lock excludes replay and C merge. Receiver can
// retire first or last; no source payload is opened. Proof cleanup is a
// separate lifecycle step and must wait for both authorities.
func(a *relationalAReclaimer)reclaim(ctx context.Context,dir,broot,croot,key,contract string,sensor LiveSensor)(relationalAReclaimResult,error){
 var zero relationalAReclaimResult
 if ctx==nil||a==nil||a.conn==nil{return zero,errors.New("missing A reclaimer")}
 if e:=sensoringest.CheckCorrelationPublicationRoots(dir,broot,croot,contract);e!=nil{return zero,e}
 meta,e:=readReclaimReceipt(dir,key);if e!=nil{return zero,e}
 if meta.SensorID!=sensor.SensorID||!safeID.MatchString(sensor.SensorID)||!uuidPattern.MatchString(sensor.SensorUUID){return zero,errors.New("A reclamation sensor identity mismatch")}
 bproof,e:=sensoringest.ReadCorrelationVerificationProof(broot,key,meta);if e!=nil{return zero,e}
 cproof,e:=sensoringest.ReadCorrelationCompletion(croot,key,meta,contract);if e!=nil{return zero,e}
 pin:=strings.TrimSuffix(string(bproof),"\n")
 batch:=sensorsor.ID("receiver-live-batch-v1",sensor.SensorUUID,string(meta.Stream),meta.BatchID)
 plan:=sensorsor.BatchSQL{SensorUUID:sensor.SensorUUID,Stream:string(meta.Stream),WireBatchID:meta.BatchID,BatchUUID:batch}
 tx,e:=a.conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.ReadCommitted});if e!=nil{return zero,e};defer tx.Rollback(context.Background())
 if e=lockBulkOriginals(ctx,tx,[]sensorsor.BatchSQL{plan});e!=nil{return zero,e}
 if a.slotLedger{
  var nativePending bool
  if e=tx.QueryRow(ctx,"SELECT EXISTS(SELECT 1 FROM pathfinder_slot_lab.member WHERE batch_id=$1::uuid AND native AND reclaimed_at IS NULL)",batch).Scan(&nativePending);e!=nil{return zero,e}
  if nativePending{return zero,errors.New("slot-owned original requires slot reclamation")}
 }
 disposition,e:=readCommittedDisposition(ctx,tx,meta,key,contract,sensor,pin,batch);if e!=nil{return zero,e}
 if disposition!=cproof.CorrelationDisposition{return zero,errors.New("A reclamation C proof differs from SQL")}
 var result relationalAReclaimResult
 if e=tx.QueryRow(ctx,"SELECT removed_records,already_reclaimed FROM pathfinder_a_stage.reclaim_committed($1::uuid,$2,$3,$4,$5,$6,$7,$8,$9)",batch,pin,contract,disposition.SummarizedRecords,disposition.IndividualRecords,disposition.ExpiredRecords,disposition.SourceReports,disposition.RetainedReports,disposition.ExpiredReports).Scan(&result.Removed,&result.Replay);e!=nil{return zero,e}
 if result.Replay&&result.Removed!=0||!result.Replay&&result.Removed!=int64(meta.RecordCount){return zero,errors.New("A reclamation count mismatch")}
 if e=tx.Commit(ctx);e!=nil{return zero,e};return result,nil
}

// Fixture cursor advances by the exact committed-at and batch identity.
// Reclaimed-at remains the durable database checkpoint.
type relationalReclaimCursor struct{At time.Time;Batch string}
type relationalReclaimPass struct{Examined,Deferred,Completed,Records,Replayed int64}
type relationalReclaimItem struct{
 at time.Time
 batch,sensorUUID,stream,wire,reference string
 committed bool
}
func(a *relationalAReclaimer)reclaimPage(ctx context.Context,cursor *relationalReclaimCursor,limit int)([]relationalReclaimItem,error){
 if ctx==nil||a==nil||a.conn==nil||cursor==nil||limit<1||limit>10000{return nil,errors.New("invalid A reclamation discovery")}
 at,batch:=cursor.At,cursor.Batch
 if at.IsZero(){at=time.Unix(0,0).UTC();batch="00000000-0000-0000-0000-000000000000"}
 if !uuidPattern.MatchString(batch){return nil,errors.New("invalid reclamation cursor")}
 query:=`WITH pending AS MATERIALIZED (
 SELECT batch_id,committed_at FROM pathfinder_a_stage.batch_completion
 WHERE reclaimed_at IS NULL AND (committed_at,batch_id)>($1::timestamptz,$2::uuid)
 ORDER BY committed_at,batch_id LIMIT $3
 )
 SELECT p.committed_at,p.batch_id::text,b.sensor_id::text,b.stream,b.wire_batch_id,b.custody_reference,c.batch_id IS NOT NULL
 FROM pending p JOIN pathfinder.sensor_batch b USING(batch_id)
 LEFT JOIN pathfinder_c_retained.batch_completion c USING(batch_id)
 ORDER BY p.committed_at,p.batch_id`
 if a.slotLedger{query=strings.Replace(query,"WHERE reclaimed_at IS NULL AND","WHERE reclaimed_at IS NULL AND NOT EXISTS(SELECT 1 FROM pathfinder_slot_lab.member m WHERE m.batch_id=pathfinder_a_stage.batch_completion.batch_id AND m.native) AND",1)}
 rows,e:=a.conn.Query(ctx,query,at,batch,limit)
 if e!=nil{return nil,e}
 page:=make([]relationalReclaimItem,0,limit)
 for rows.Next(){var item relationalReclaimItem
  if e=rows.Scan(&item.at,&item.batch,&item.sensorUUID,&item.stream,&item.wire,&item.reference,&item.committed);e!=nil{rows.Close();return nil,e}
  page=append(page,item)
 }
 e=rows.Err();rows.Close();if e!=nil{return nil,e}

 return page,nil
}

func(a *relationalAReclaimer)reclaimItem(ctx context.Context,o LiveOptions,opts relationalDispatchOptions,item relationalReclaimItem)(relationalReclaimPass,error){
 result:=relationalReclaimPass{Examined:1}
 if !item.committed{result.Deferred++;return result,nil}
 var sensor LiveSensor;found:=false
 for _,s:=range o.roster(){if s.SensorUUID==item.sensorUUID{sensor=s;found=true;break}}
 if !found{return result,errors.New("pending reclamation sensor not registered in roster")}
 key,e:=sensoringest.ReadyKey(sensor.SensorID,sensoringest.Stream(item.stream),item.wire);if e!=nil{return result,e}
 if receiverBatchReference(key)!=item.reference{return result,errors.New("pending reclamation custody reference mismatch")}
 // C SQL alone is not authority. The exact B and C files and SQL
 // coverage are still required by reclaim(), under the original lock.
 meta,e:=readReclaimReceipt(opts.ReadyRoot,key);if e!=nil{return result,e}
 if _,e=sensoringest.ReadCorrelationCompletion(opts.CRoot,key,meta,opts.Contract);e!=nil{
  if errors.Is(e,os.ErrNotExist){result.Deferred++;return result,nil}
  return result,e
 }
 cleaned,e:=a.reclaim(ctx,opts.ReadyRoot,opts.BRoot,opts.CRoot,key,opts.Contract,sensor);if e!=nil{return result,e}
 if cleaned.Replay{result.Replayed++}else{result.Completed++;result.Records+=cleaned.Removed}
 return result,nil
}

type adaptiveReclaimWorker struct{
 a *relationalAReclaimer
 open reclaimConnectionFactory
}
func(w *adaptiveReclaimWorker)close(){closeReclaimConnection(w.a);w.a=nil}
// A direct fixture invocation exercises reconnect and exact per-original
// proof checks without maintaining an alternate worker-pool interface.
func(w *adaptiveReclaimWorker)run(ctx context.Context,o LiveOptions,opts relationalDispatchOptions,item relationalReclaimItem,timeout time.Duration)(relationalReclaimPass,error){
 deferred:=relationalReclaimPass{Examined:1,Deferred:1}
 if !item.committed{return deferred,nil}
 task,cancel:=context.WithTimeout(ctx,timeout);defer cancel()
 if w.a!=nil&&w.a.conn.IsClosed(){w.close()}
 if w.a==nil{
  a,e:=w.open(task);if e!=nil{
   if reclaimRetryable(e,errors.Is(task.Err(),context.DeadlineExceeded)){return deferred,nil}
   return relationalReclaimPass{},e
  };w.a=a
 }
 result,e:=w.a.reclaimItem(task,o,opts,item)
 if e!=nil&&(reclaimRetryable(e,errors.Is(task.Err(),context.DeadlineExceeded))){
  // An ambiguous commit is never assumed successful. Discard the
  // connection and rediscover from durable reclaimed_at on the next
  // sweep; if committed, the item is no longer pending.
  w.close()
  return deferred,nil
 }
 return result,e
}

// Single-page reference path retained for the exact existing PostgreSQL
// lifecycle regression. Retained services do not call this path.
func(a *relationalAReclaimer)reclaimPass(ctx context.Context,o LiveOptions,opts relationalDispatchOptions,cursor *relationalReclaimCursor,limit int)(relationalReclaimPass,error){
 var total relationalReclaimPass
 if ctx==nil||!o.validRoster(){return total,errors.New("invalid A reclamation pass")}
 if _,ok:=ctx.Deadline();!ok{return total,errors.New("bounded A reclamation context required")}
 if e:=sensoringest.CheckCorrelationPublicationRoots(opts.ReadyRoot,opts.BRoot,opts.CRoot,opts.Contract);e!=nil{return total,e}
 page,e:=a.reclaimPage(ctx,cursor,limit);if e!=nil{return total,e}
 for _,item:=range page{
  p,e:=a.reclaimItem(ctx,o,opts,item);if e!=nil{return total,e}
  total.Examined+=p.Examined;total.Deferred+=p.Deferred;total.Completed+=p.Completed;total.Records+=p.Records;total.Replayed+=p.Replayed
  *cursor=relationalReclaimCursor{At:item.at,Batch:item.batch}
 }
 if len(page)<limit{*cursor=relationalReclaimCursor{}}
 return total,nil
}
