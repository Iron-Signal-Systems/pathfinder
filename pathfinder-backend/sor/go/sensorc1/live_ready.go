package sensorc1

import(
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "fmt"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
)

// LiveSensor identifies an operator-authorized registered sensor. The
// caller must bind this mapping to the database registration and receiver
// policy before admitting any work. READY metadata never chooses a UUID.
type LiveSensor struct{SensorID,SensorUUID string}

// PrepareLiveReady reads one durable original without a frozen roster.
// A and B call separately with their own read-only custody access.
// No synthetic historical archive identity, SQL commit or ACK is issued.
func PrepareLiveReady(directory,key string,sensor LiveSensor,independent bool,relational ...bool)(sensorsor.BatchSQL,error){
 if len(relational)==1&&relational[0]{return prepareLiveRelational(context.Background(),directory,key,sensor,independent,0,0,nil)}
 var zero sensorsor.BatchSQL
 if !safeID.MatchString(sensor.SensorID)||!uuidPattern.MatchString(sensor.SensorUUID){return zero,errors.New("C1 live: invalid registered sensor")}
 meta,body,err:=sensoringest.ReadReady(directory,key);if err!=nil{return zero,err}
 if meta.SensorID!=sensor.SensorID||!localDigest(meta.SHA256){return zero,errors.New("C1 live: custody identity mismatch")}
 version,err:=localSegmentVersion(meta.Stream,meta.SchemaVersion)
 if err!=nil||version!=meta.SchemaVersion||(meta.Stream==sensoringest.Observations&&version!="6"){return zero,errors.New("C1 live: managed wire profile mismatch")}
 // Content-addressed logical segment describes the original raw payload.
 // Identical content from distinct wire batches may share this immutable
 // segment; batch identity remains separately bound to the wire batch ID.
 segmentID:=sensorsor.ID("receiver-live-segment-v1",sensor.SensorUUID,string(meta.Stream),meta.SHA256)
 batchID:=sensorsor.ID("receiver-live-batch-v1",sensor.SensorUUID,string(meta.Stream),meta.BatchID)
 in:=Input{SensorID:sensor.SensorID,SensorUUID:sensor.SensorUUID,Stream:meta.Stream,SchemaVersion:version,WireBatchID:meta.BatchID,BatchUUID:batchID,SegmentOrdinalStart:1,Payload:body}
 var evidence *sensorsor.Evidence
 if independent&&meta.Stream==sensoringest.Observations{
  // B uses a separate source read and the V5 equivalence oracle rather
  // than A's V6 projector. Preserve exact original compact raw JSON.
  evidence=sensorsor.NewNativeBorrowedRaw()
  ctx:=sensorsor.Context{SensorUUID:sensor.SensorUUID,BatchUUID:batchID,StartOrdinal:1}
  remaining:=body
  for len(remaining)>0{
   raw,rest,found:=bytes.Cut(remaining,[]byte{'\n'})
   if !found||len(raw)==0||len(raw)>sensoringest.MaxRecordBytes||evidence.Count>=sensoringest.MaxBatchRecords||bytes.IndexByte(raw,'\r')>=0{return zero,errors.New("C1 live B: invalid record framing")}
   remaining=rest
   _,old,err:=v6.DecodeCanonical(raw,sensor.SensorID);if err!=nil{return zero,err}
   restored,err:=json.Marshal(old);if err!=nil{return zero,err}
   // The temporary restored buffer is owned by this invocation. Replace
   // the borrowed V5 raw cell immediately with the original READY bytes.
   if err=evidence.AppendValidatedNative("observations",ctx,int64(evidence.Count+1),restored,sensor.SensorID);err!=nil{return zero,err}
   table:=evidence.Tables["sensor_observation"]
   row:=table.NativeRows[evidence.Count-1];row[len(row)-1]=json.RawMessage(raw)
  }
 }else{
  prepared,err:=prepareWithVerifiedDigest(in,true,meta.SHA256);if err!=nil{return zero,err}
  evidence=prepared.Evidence
 }
 if evidence.Count!=meta.RecordCount{return zero,fmt.Errorf("C1 live: record count %d differs from custody %d",evidence.Count,meta.RecordCount)}
 plan:=sensorsor.BatchSQL{SensorUUID:sensor.SensorUUID,SegmentUUID:segmentID,BatchUUID:batchID,Stream:string(meta.Stream),WireBatchID:meta.BatchID,SchemaVersion:version,SegmentFilename:meta.SHA256+".ndjson",SegmentSHA:meta.SHA256,SegmentReference:"receiver-payload-sha256:"+meta.SHA256,SegmentBytes:int64(meta.PayloadBytes),SegmentRecords:int64(meta.RecordCount),SHA:meta.SHA256,Reference:receiverBatchReference(key),Bytes:meta.PayloadBytes,PreservedAt:meta.PreservedAt,Evidence:evidence}
 if err=plan.Validate();err!=nil{return zero,err}
 return plan,nil
}
