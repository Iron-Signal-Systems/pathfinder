package sensorc1

import(
 "errors"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
)

// Resolve the immutable original identity and exact receiver receipt for
// native wireless A, independent B and C. The receipt supplies expected
// bounds, not proof of a committed or verified original. Each stage must
// validate its own source traversal and durable SQL/proof boundary.
func wirelessOriginalPlan[T w.Facts](directory,key string,sensor LiveSensor)(sensoringest.ReadyReceipt,sensorsor.BatchSQL,error){
 m,e:=sensoringest.ReadReadyReceipt(directory,key);if e!=nil{return m,sensorsor.BatchSQL{},e}
 if !safeID.MatchString(sensor.SensorID)||!uuidPattern.MatchString(sensor.SensorUUID)||
 m.SensorID!=sensor.SensorID||!bulk.IsWirelessStream(string(m.Stream))||string(m.Stream)!=w.Stream[T]()||
 m.SchemaVersion!="1"||!localDigest(m.SHA256)||!m.HasObservedRange()||m.LastObservedAt.Before(m.FirstObservedAt){
  return m,sensorsor.BatchSQL{},errors.New("C1 wireless: invalid original identity or bounds")
 }
 plan:=sensorsor.BatchSQL{
  SensorUUID:sensor.SensorUUID,SegmentUUID:sensorsor.ID("receiver-live-segment-v1",sensor.SensorUUID,string(m.Stream),m.SHA256),
  BatchUUID:sensorsor.ID("receiver-live-batch-v1",sensor.SensorUUID,string(m.Stream),m.BatchID),
  Stream:string(m.Stream),WireBatchID:m.BatchID,SchemaVersion:"1",SegmentFilename:m.SHA256+".ndjson",SegmentSHA:m.SHA256,
  SegmentReference:"receiver-payload-sha256:"+m.SHA256,SegmentBytes:int64(m.PayloadBytes),SegmentRecords:int64(m.RecordCount),
  SHA:m.SHA256,Reference:receiverBatchReference(key),Bytes:m.PayloadBytes,PreservedAt:m.PreservedAt,Evidence:sensorsor.NewRelationalNative(),
 }
 plan.Evidence.Count=m.RecordCount;plan.Evidence.First=m.FirstObservedAt;plan.Evidence.Last=m.LastObservedAt
 return m,plan,nil
}
