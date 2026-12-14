package retention

import (
 "context"
 "errors"
 "fmt"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
 "github.com/jackc/pgx/v5"
)

// BatchStatus records conservative batch coverage of a time range. Complete
// means the bounded metadata query was not truncated; it does not mean the
// range is sealed against late deliveries. Verified means all matching
// batches have exact completed retirement receipts.
type BatchStatus struct {
 Checked int
 Pending int
 Complete bool
 Verified bool
}

// CheckRangeBatches reads only batch metadata, not individual observations.
// Include any batch whose inclusive observed range intersects [start,end).
// This intentionally over-includes batches spanning a cohort boundary.
// An unresolved mixed-age batch blocks all intersecting cohorts.
// An empty batch result is not proof that a partition is empty.
func CheckRangeBatches(ctx context.Context, tx pgx.Tx, ready string, stream sensoringest.Stream, start,end time.Time, limit int)(BatchStatus,error){
 var out BatchStatus
 if ctx==nil||tx==nil||start.IsZero()||end.IsZero()||!start.Before(end)||limit<1||limit>10000{
  return out,errors.New("invalid bounded batch inventory")
 }
 switch stream{
 case sensoringest.Observations,sensoringest.Conntrack,sensoringest.Identity,sensoringest.Health:
 default:if !bulk.IsWirelessStream(string(stream)){return out,errors.New("unsupported retention stream")}
 }
 rows,e:=tx.Query(ctx,`SELECT s.sensor_key,b.stream,b.wire_batch_id,b.schema_version,
 b.payload_sha256::text,b.payload_bytes,b.record_count,
 coalesce(c.indexed_record_count,0),b.retention_mixed_floor,b.retention_original_records,b.retention_ordinal_sha256
 FROM pathfinder.sensor_batch b
 JOIN pathfinder.sensor s ON s.sensor_id=b.sensor_id
 LEFT JOIN pathfinder.sensor_batch_index_completion c ON c.batch_id=b.batch_id
 WHERE b.stream=$1 AND b.first_observed_at < $3::timestamptz + CASE WHEN b.stream IN ('wifi','bluetooth_classic','bluetooth_le') THEN interval '1 microsecond' ELSE interval '0' END AND b.last_observed_at>=$2
 ORDER BY b.batch_id LIMIT $4`,string(stream),start.UTC(),end.UTC(),limit+1)
 if e!=nil{return out,e}
 defer rows.Close()
 pins:=make([]BatchPin,0)
 for rows.Next(){
  var p BatchPin
  var kind string
  if e=rows.Scan(&p.SensorKey,&kind,&p.WireBatchID,&p.SchemaVersion,&p.PayloadSHA256,&p.PayloadBytes,&p.RecordCount,&p.IndexedRecords,&p.MixedFloor,&p.OriginalRecords,&p.OrdinalDigest);e!=nil{return BatchStatus{},e}
  p.Stream=sensoringest.Stream(kind)
  if p.Stream!=stream{return BatchStatus{},errors.New("unexpected batch stream")}
  pins=append(pins,p)
 }
 if e=rows.Err();e!=nil{return BatchStatus{},e}
 rows.Close()
 if len(pins)>limit{return out,nil}
 out.Complete=true
 for _,p:=range pins{
  if e=ctx.Err();e!=nil{return BatchStatus{},e}
  ok,e:=VerifyRetiredBatch(ready,p)
  if e!=nil{return BatchStatus{},fmt.Errorf("batch verification: %w",e)}
  out.Checked++
  if !ok{out.Pending++}
 }
 out.Verified=out.Checked>0&&out.Pending==0
 return out,nil
}
