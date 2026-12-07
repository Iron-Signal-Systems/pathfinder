package retention

import (
 "context"
 "errors"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/jackc/pgx/v5"
)

type CorrelationReport struct {
 Records,Keys,Sightings int64
 AlreadyComplete bool
}

// CorrelateBatch publishes hourly relationships from a single completed,
// independently retired observation batch. No source payload is opened.
// The coverage reservation and all aggregate updates commit together.
// Provisioning the corresponding correlation partitions is a separate
// maintenance operation; missing partitions cause a safe rollback.
func CorrelateBatch(ctx context.Context,conn *pgx.Conn,ready,batchID string)(CorrelationReport,error){
 var out CorrelationReport
 if ctx==nil||conn==nil||batchID==""{return out,errors.New("invalid correlation request")}
 if _,ok:=ctx.Deadline();!ok{return out,errors.New("bounded correlation context required")}
 tx,e:=conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.ReadCommitted});if e!=nil{return out,e}
 defer tx.Rollback(context.Background())
 for _,q:=range []string{"SET LOCAL timezone='UTC'","SET LOCAL search_path=pg_catalog,pg_temp","SET LOCAL lock_timeout='2s'","SET LOCAL statement_timeout='60s'"}{
  if _,e=tx.Exec(ctx,q);e!=nil{return out,e}
 }
 var db,stream string
 if e=tx.QueryRow(ctx,"SELECT current_database()").Scan(&db);e!=nil{return out,e}
 if db!="pathfinder_c1_clone"{return out,errors.New("authorized SoR clone required")}
 // The same admission row is exclusively locked by expiration. A shared
 // lock protects the retained source range until publication commits.
 if e=tx.QueryRow(ctx,"SELECT stream FROM pathfinder.sensor_retention_floor WHERE stream='observations' FOR SHARE").Scan(&stream);e!=nil{return out,e}
 var p BatchPin
 var first,last time.Time
 var admitted bool
 if e=tx.QueryRow(ctx,`SELECT s.sensor_key,b.stream,b.wire_batch_id,b.schema_version,b.payload_sha256::text,
 b.payload_bytes,b.record_count,coalesce(c.indexed_record_count,0),b.retention_mixed_floor,b.retention_original_records,b.retention_ordinal_sha256,b.first_observed_at,b.last_observed_at,
 b.first_observed_at>=f.admitted_from
 FROM pathfinder.sensor_batch b JOIN pathfinder.sensor s ON s.sensor_id=b.sensor_id
 LEFT JOIN pathfinder.sensor_batch_index_completion c ON c.batch_id=b.batch_id
 JOIN pathfinder.sensor_retention_floor f ON f.stream=b.stream
 WHERE b.batch_id=$1::text::uuid AND b.stream='observations'`,batchID).Scan(&p.SensorKey,&stream,&p.WireBatchID,&p.SchemaVersion,&p.PayloadSHA256,&p.PayloadBytes,&p.RecordCount,&p.IndexedRecords,&p.MixedFloor,&p.OriginalRecords,&p.OrdinalDigest,&first,&last,&admitted);e!=nil{return out,e}
 p.Stream=sensoringest.Stream(stream)
 // Reserve once per original. Concurrent duplicate work waits for the
 // winner; if it aborts, the next transaction can reserve and retry.
 tag,e:=tx.Exec(ctx,`INSERT INTO pathfinder_correlation.batch_coverage(batch_id,source_records,relationship_keys,relationship_sightings,projection_version)
 VALUES($1::text::uuid,$2,0,0,1) ON CONFLICT(batch_id) DO NOTHING`,batchID,p.RecordCount);if e!=nil{return out,e}
 if tag.RowsAffected()==0{
  if e=tx.QueryRow(ctx,"SELECT source_records,relationship_keys,relationship_sightings FROM pathfinder_correlation.batch_coverage WHERE batch_id=$1::text::uuid AND projection_version=1",batchID).Scan(&out.Records,&out.Keys,&out.Sightings);e!=nil{return CorrelationReport{},e}
  if out.Records!=p.RecordCount{return CorrelationReport{},errors.New("correlation coverage metadata mismatch")}
  out.AlreadyComplete=true
  if e=tx.Commit(ctx);e!=nil{return CorrelationReport{},e}
  return out,nil
 }
 if !admitted{return out,errors.New("source batch overlaps expired observation range")}
 ok,e:=VerifyRetiredBatch(ready,p);if e!=nil{return out,e}
 if !ok{return out,errors.New("independent batch retirement incomplete")}
 // A verified original can be partially expired before initial projection.
 // Refuse incomplete relational coverage rather than publish partial counts.
 var count int64
 if e=tx.QueryRow(ctx,"SELECT count(*) FROM pathfinder.sensor_observation WHERE batch_id=$1::text::uuid AND observed_at BETWEEN $2 AND $3",batchID,first,last).Scan(&count);e!=nil{return out,e}
 if count!=p.RecordCount{return out,errors.New("retained source row count differs from verified original")}
 if e=tx.QueryRow(ctx,`WITH extracted AS MATERIALIZED (
 SELECT * FROM pathfinder_correlation.extract_batch($1::text::uuid,$2,$3)
 ), published AS (
 INSERT INTO pathfinder_correlation.hourly_relationship AS h
 (hour_start,sensor_id,interface_name,interface_index,vlan_id,kind,name,ip,sightings,first_ns,last_ns)
 SELECT hour_start,sensor_id,interface_name,interface_index,vlan_id,kind,name,ip,sightings,first_ns,last_ns
 FROM extracted ORDER BY hour_start,ip,kind,name,sensor_id,interface_name,interface_index,vlan_id
 ON CONFLICT(hour_start,ip,kind,name,sensor_id,interface_name,interface_index,vlan_id)
 DO UPDATE SET sightings=h.sightings+excluded.sightings,
 first_ns=least(h.first_ns,excluded.first_ns),last_ns=greatest(h.last_ns,excluded.last_ns)
 RETURNING 1
 ) SELECT (SELECT count(*) FROM published),coalesce((SELECT sum(sightings) FROM extracted),0)::bigint`,batchID,first,last).Scan(&out.Keys,&out.Sightings);e!=nil{return CorrelationReport{},e}
 tag,e=tx.Exec(ctx,"UPDATE pathfinder_correlation.batch_coverage SET relationship_keys=$2,relationship_sightings=$3,completed_at=clock_timestamp() WHERE batch_id=$1::text::uuid",batchID,out.Keys,out.Sightings);if e!=nil{return CorrelationReport{},e}
 if tag.RowsAffected()!=1{return CorrelationReport{},errors.New("correlation coverage update failed")}
 out.Records=count
 if e=tx.Commit(ctx);e!=nil{return CorrelationReport{},e}
 return out,nil
}
