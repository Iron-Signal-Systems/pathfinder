package retention

import (
 "context"
 "errors"
 "fmt"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/jackc/pgx/v5"
)

type correlationWork struct{
 id string
 pin BatchPin
 first,last time.Time
}

// ProcessCorrelation selects bounded pending relational batches, skipping
// originals not yet retired. Each completed original commits separately;
// no archive read, duplicate source copy or separate database.
func ProcessCorrelation(ctx context.Context,conn *pgx.Conn,ready string,spaces map[string]Tier,scanLimit,workLimit int)(CorrelationReport,int,error){
 var total CorrelationReport
 if ctx==nil||conn==nil||scanLimit<1||scanLimit>10000||workLimit<1||workLimit>scanLimit{return total,0,errors.New("invalid correlation scheduling bounds")}
 if _,ok:=ctx.Deadline();!ok{return total,0,errors.New("bounded correlation context required")}
 rows,e:=conn.Query(ctx,`SELECT b.batch_id::text,s.sensor_key,b.wire_batch_id,b.schema_version,b.payload_sha256::text,b.payload_bytes,b.record_count,c.indexed_record_count,b.retention_mixed_floor,b.retention_original_records,b.retention_ordinal_sha256,b.first_observed_at,b.last_observed_at
 FROM pathfinder.sensor_batch b JOIN pathfinder.sensor s ON s.sensor_id=b.sensor_id
 JOIN pathfinder.sensor_batch_index_completion c ON c.batch_id=b.batch_id
 JOIN pathfinder.sensor_retention_floor f ON f.stream=b.stream
 LEFT JOIN pathfinder_correlation.batch_coverage p ON p.batch_id=b.batch_id
 WHERE b.stream='observations' AND p.batch_id IS NULL AND b.first_observed_at>=f.admitted_from
 ORDER BY b.first_observed_at,b.batch_id LIMIT $1`,scanLimit)
 if e!=nil{return total,0,e}
 work:=make([]correlationWork,0)
 for rows.Next(){
  var w correlationWork
  w.pin.Stream=sensoringest.Observations
  if e=rows.Scan(&w.id,&w.pin.SensorKey,&w.pin.WireBatchID,&w.pin.SchemaVersion,&w.pin.PayloadSHA256,&w.pin.PayloadBytes,&w.pin.RecordCount,&w.pin.IndexedRecords,&w.pin.MixedFloor,&w.pin.OriginalRecords,&w.pin.OrdinalDigest,&w.first,&w.last);e!=nil{rows.Close();return total,0,e}
  work=append(work,w)
 }
 e=rows.Err();rows.Close();if e!=nil{return total,0,e}
 done:=0
 prepared:=map[time.Time]bool{}
 midnight:=func(t time.Time)time.Time{t=t.UTC();return time.Date(t.Year(),t.Month(),t.Day(),0,0,0,0,time.UTC)}
 for _,w:=range work{
  if done>=workLimit{break}
  if e=ctx.Err();e!=nil{return total,done,e}
  ok,e:=VerifyRetiredBatch(ready,w.pin);if e!=nil{return total,done,e}
  if !ok{continue}
  lo,hi:=midnight(w.first),midnight(w.last)
  if hi.Before(lo)||hi.Sub(lo)>31*24*time.Hour{return total,done,errors.New("unsupported correlation batch date span")}
  for d:=lo;!d.After(hi);d=d.AddDate(0,0,1){
   if prepared[d]{continue}
   if _,e=ProvisionCorrelationDay(ctx,conn,spaces,d);e!=nil{return total,done,fmt.Errorf("correlation provision %s: %w",d,e)}
   prepared[d]=true
  }
  r,e:=CorrelateBatch(ctx,conn,ready,w.id);if e!=nil{return total,done,e}
  if !r.AlreadyComplete{total.Records+=r.Records;total.Keys+=r.Keys;total.Sightings+=r.Sightings;done++}
 }
 return total,done,nil
}
