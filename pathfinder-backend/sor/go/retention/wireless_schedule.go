package retention

import(
 "context"
 "errors"
 "sort"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/jackc/pgx/v5"
)

type WirelessMaintenanceReport struct{
 Provisioned,Correlated,Moved,Expired int
 SourceRecords,RepresentedReports,RelationshipKeys,RelationshipSightings int64
 GC WirelessGCReport
}
type WirelessMaintenanceState struct{NextStream int;GC WirelessGCState;turn bool}

// RunWirelessCandidatePass uses the existing policy and budgets. Explicit
// isolated caller only; no new daemon. Never interprets candidate B
// checkpoints as retired custody.
func RunWirelessCandidatePass(ctx context.Context,conn *pgx.Conn,ready string,s MaintenanceSettings,state *WirelessMaintenanceState)(WirelessMaintenanceReport,error){
 return runWirelessPass(ctx,conn,ready,s,state,true,s.CorrelationBatchesPerPass,s.MaxMovesPerPass,s.MaxExpirationsPerPass)
}
func runWirelessPass(ctx context.Context,conn *pgx.Conn,ready string,s MaintenanceSettings,state *WirelessMaintenanceState,isolated bool,correlationLimit,moveLimit,expireLimit int)(WirelessMaintenanceReport,error){
 var out WirelessMaintenanceReport
 spaces,e:=s.spaces();if e!=nil{return out,e}
 if ctx==nil||conn==nil||state==nil||s.CorrelationBatchesPerPass<1||s.CorrelationBatchesPerPass>s.BatchLimit{return out,errors.New("invalid wireless pass settings")}
 if _,ok:=ctx.Deadline();!ok{return out,errors.New("bounded wireless pass required")}
 if state.NextStream<0||state.NextStream>=len(wirelessStreams){return out,errors.New("invalid wireless scheduler cursor")}
 if isolated{if e=sensoringest.CheckWirelessCandidateRoot(ready);e!=nil{return out,e}}else{
  if e=sensoringest.CheckVerificationRoot(ready);e!=nil{return out,e}
  var admitted bool
  if e=conn.QueryRow(ctx,"SELECT EXISTS(SELECT 1 FROM pg_constraint WHERE conrelid='pathfinder.sensor_batch'::regclass AND conname='sensor_batch_wire_schema_wireless_check' AND convalidated)").Scan(&admitted);e!=nil{return out,e}
  if !admitted{return out,sensoringest.ErrUnsupported}
 }
 if correlationLimit<0||correlationLimit>s.CorrelationBatchesPerPass||moveLimit<0||moveLimit>s.MaxMovesPerPass||expireLimit<0||expireLimit>s.MaxExpirationsPerPass{return out,errors.New("invalid shared wireless maintenance budgets")}
 out.Provisioned,e=ProvisionWirelessCandidate(ctx,conn,spaces,s.FastSpace,s.AheadDays);if e!=nil{return out,e}
 // Rotate stream priority between passes; bounded scans and original commits.
 for step:=0;step<len(wirelessStreams)&&out.Correlated<correlationLimit;step++{
  stream:=wirelessStreams[(state.NextStream+step)%len(wirelessStreams)]
  rows,e:=conn.Query(ctx,`SELECT b.batch_id::text,s.sensor_key,b.stream,b.wire_batch_id,b.schema_version,b.payload_sha256::text,b.payload_bytes,b.record_count,c.indexed_record_count,b.retention_mixed_floor,b.retention_original_records,b.retention_ordinal_sha256
 FROM pathfinder.sensor_batch b JOIN pathfinder.sensor s USING(sensor_id)
 JOIN pathfinder.sensor_batch_index_completion c USING(batch_id)
 JOIN pathfinder.sensor_retention_floor f ON f.stream=b.stream
 LEFT JOIN pathfinder_correlation.wireless_batch_coverage p USING(batch_id)
 WHERE b.stream=$1 AND b.schema_version='1' AND p.batch_id IS NULL AND b.first_observed_at>=f.admitted_from
 ORDER BY b.first_observed_at,b.batch_id LIMIT $2`,stream,s.BatchLimit)
  if e!=nil{return out,e}
  type item struct{id string;pin BatchPin}
  work:=[]item{}
  for rows.Next(){var x item;var kind string
   if e=rows.Scan(&x.id,&x.pin.SensorKey,&kind,&x.pin.WireBatchID,&x.pin.SchemaVersion,&x.pin.PayloadSHA256,&x.pin.PayloadBytes,&x.pin.RecordCount,&x.pin.IndexedRecords,&x.pin.MixedFloor,&x.pin.OriginalRecords,&x.pin.OrdinalDigest);e!=nil{rows.Close();return out,e}
   x.pin.Stream=sensoringest.Stream(kind);work=append(work,x)
  };e=rows.Err();rows.Close();if e!=nil{return out,e}
  for _,x:=range work{
   if out.Correlated>=correlationLimit{break}
   if e=ctx.Err();e!=nil{return out,e}
   if x.pin.MixedFloor!=nil||x.pin.OriginalRecords!=nil||x.pin.OrdinalDigest!=nil{return out,errors.New("wireless mixed disposition not enabled")}
   ok,e:=VerifyRetiredBatch(ready,x.pin);if e!=nil{return out,e};if !ok{continue}
   var records,reports,keys,sightings int64;var already bool
   e=conn.QueryRow(ctx,"SELECT * FROM pathfinder_correlation.merge_wireless_candidate_batch($1::text::uuid)",x.id).Scan(&records,&reports,&keys,&sightings,&already);if e!=nil{return out,e}
   if !already{out.Correlated++;out.SourceRecords+=records;out.RepresentedReports+=reports;out.RelationshipKeys+=keys;out.RelationshipSightings+=sightings}
  }
 }
 state.NextStream=(state.NextStream+1)%len(wirelessStreams)
 tx,e:=conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.RepeatableRead,AccessMode:pgx.ReadOnly});if e!=nil{return out,e};defer tx.Rollback(context.Background())
 if e=correlationProvisionSettings(ctx,tx);e!=nil{return out,e}
 var now time.Time;if e=tx.QueryRow(ctx,"SELECT clock_timestamp()").Scan(&now);e!=nil{return out,e}
 inv,e:=wirelessProvisionInventory(ctx,tx);if e!=nil{return out,e}
 if e=tx.Commit(ctx);e!=nil{return out,e}
 cut,e:=s.Policy.At(now);if e!=nil{return out,e}
 days:=[]time.Time{};seen:=map[time.Time]bool{}
 for _,l:=range inv{if !seen[l.start]{seen[l.start]=true;days=append(days,l.start)}}
 sort.Slice(days,func(i,j int)bool{return days[i].Before(days[j])})
 for _,day:=range days{
  if day.AddDate(0,0,1).After(cut.FastBefore){break}
  _,tier,e:=wirelessCohort(inv,day,spaces);if e!=nil{return out,e}
  want,e:=cut.ClosedCohortTier(day,day.AddDate(0,0,1),true);if e!=nil{return out,e}
  if want==Expired{
   if out.Expired>=expireLimit{continue}
   if e=ExpireWirelessCandidate(ctx,conn,ready,s.Policy,spaces,day,s.BatchLimit);e!=nil{return out,e}
   out.Expired++;continue
  }
  if out.Moved>=moveLimit||tierRank(want)<=tierRank(tier){continue}
  target:=s.WarmSpace;if want==Cold{target=s.ColdSpace}
  if e=MoveWirelessCandidate(ctx,conn,ready,s.Policy,spaces,day,target,s.BatchLimit);e!=nil{return out,e}
  out.Moved++
 }
 out.GC,e=ReclaimWirelessCandidate(ctx,conn,&state.GC,s.BatchLimit)
 return out,e
}
