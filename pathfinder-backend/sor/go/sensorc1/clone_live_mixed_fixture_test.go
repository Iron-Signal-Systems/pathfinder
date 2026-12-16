package sensorc1

import (
 "context"
 "errors"
 "fmt"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "github.com/jackc/pgx/v5"
 "github.com/jackc/pgx/v5/pgtype"
)

// commitMixedOriginal runs only after a normal admission refusal or
// conflicting replay. The first pass pins metadata, the second copies
// retained rows. Both prove the full original; no payload is persisted
// outside READY. A stable stream floor and original lock fence the commit.
func(w *LocalPGWriter)commitMixedOriginal(ctx context.Context,directory,key string,sensor LiveSensor)(int,bool,error){
 meta,e:=sensoringest.ReadReadyReceipt(directory,key);if e!=nil{return 0,false,e}
 if !meta.HasObservedRange(){return 0,false,nil}
 original,e:=liveOriginalPlan(meta,key,sensor);if e!=nil{return 0,false,e}
 var gate *liveControlGate
 var v7writer *candidateV7Writer
 if original.SchemaVersion=="7"{v7writer,e=prepareCandidateV7Writer(ctx,w);if e!=nil{return 0,false,e};gate=newLiveControlGate()}
 tx,e:=w.conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.ReadCommitted});if e!=nil{return 0,false,e}
 defer tx.Rollback(context.Background())
 if e=lockBulkOriginals(ctx,tx,[]sensorsor.BatchSQL{original});e!=nil{return 0,false,e}
 pin,existing,e:=readMixedPin(ctx,tx,original.BatchUUID);if e!=nil{return 0,false,e}
 floor:=pin.Floor
 if !existing{
  var boundary pgtype.Timestamptz
  if e=tx.QueryRow(ctx,"SELECT pathfinder.lock_sensor_retention_floor($1)",original.Stream).Scan(&boundary);e!=nil{return 0,false,e}
  if !boundary.Valid||boundary.InfinityModifier!=pgtype.Finite{return 0,false,nil}
  floor=boundary.Time.UTC()
 }
 if !meta.FirstObservedAt.Before(floor)||meta.LastObservedAt.Before(floor){return 0,false,nil}
 selection,e:=selectLateOriginal(ctx,directory,key,sensor,floor,nil);if e!=nil{return 0,false,e}
 plan,e:=mixedPlan(meta,key,sensor,selection);if e!=nil{return 0,false,e}
 plans:=[]sensorsor.BatchSQL{plan}
 states,segmentPresent,e:=inspectBulkOriginals(ctx,tx,plans);if e!=nil{return 0,false,e}
 if existing{
  if states[0]!=SQLComplete||!pin.matches(selection){return 0,false,errors.New("C1 live: mixed replay mismatch")}
  if e=tx.Commit(ctx);e!=nil{return 0,false,e}
  return selection.RetainedRecords,true,nil
 }
 if states[0]!=SQLNew{return 0,false,fmt.Errorf("C1 live: mixed admission refuses %s",states[0])}
 if !segmentPresent{if e=registerBulkSegment(ctx,tx,plan);e!=nil{return 0,false,e}}
 tag,e:=tx.Exec(ctx,`INSERT INTO pathfinder.sensor_batch
 (batch_id,sensor_id,stream,wire_batch_id,schema_version,payload_sha256,payload_bytes,record_count,preserved_at,custody_reference,segment_id,first_observed_at,last_observed_at,retention_mixed_floor,retention_original_records,retention_ordinal_sha256)
 VALUES ($1::text::uuid,$2::text::uuid,$3,$4,$5,$6,$7,$8,$9,$10,$11::text::uuid,$12,$13,$14,$15,$16)`,
 plan.BatchUUID,plan.SensorUUID,plan.Stream,plan.WireBatchID,plan.SchemaVersion,plan.SHA,plan.Bytes,selection.RetainedRecords,localPGTime(plan.PreservedAt),plan.Reference,plan.SegmentUUID,localPGTime(selection.RetainedFirst),localPGTime(selection.RetainedLast),floor,selection.OriginalRecords,selection.OrdinalDigest)
 if e!=nil{return 0,false,e};if tag.RowsAffected()!=1{return 0,false,errors.New("C1 live: mixed metadata insert incomplete")}
 result:=localBulkCommitResult{CopyTables:map[string]localBulkTableMetrics{}}
 actual,e:=projectMixed(ctx,directory,key,sensor,meta,floor,false,liveProjectionRecords,liveProjectionSourceBytes,func(chunk liveProjectionChunk)error{
  part:=plan;part.Evidence=chunk.Evidence
  if v7writer!=nil{
   if e:=v7writer.validateWindow(chunk.Evidence);e!=nil{return e}
   ready,e:=gate.check(ctx,tx,chunk.Evidence);if e!=nil{return e};if !ready{return nil}
   return copyProjectionTables(ctx,tx,chunk.Evidence,&result,v7writer.order,v7writer.types)
  }
  if e:=w.validateBulkOriginal(part);e!=nil{return e}
  return w.copyLiveProjection(ctx,tx,chunk.Evidence,&result)
 })
 if e!=nil{return 0,false,e}
 if actual!=selection{return 0,false,errors.New("C1 live: mixed source selection changed")}
 if gate!=nil{if e=gate.request(ctx,tx,w.conn);e!=nil{return 0,false,e}}
 if e=completeBulkBatches(ctx,tx,plans);e!=nil{return 0,false,e}
 if e=tx.Commit(ctx);e!=nil{return 0,false,fmt.Errorf("C1 live: mixed commit uncertain: %w",e)}
 return selection.RetainedRecords,true,nil
}
