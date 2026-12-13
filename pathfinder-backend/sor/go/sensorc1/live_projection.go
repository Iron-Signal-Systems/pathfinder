package sensorc1

import(
 "bytes"
 "context"
 "errors"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 v7 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv7"
)

const liveProjectionRecords=4096
const liveProjectionSourceBytes=8<<20

// Legacy callers keep their original defaults. Native retained operators
// may explicitly request a larger bounded window for large originals.
const retainedProjectionMaxRecords=16384
const retainedProjectionMaxBytes=32<<20

// A chunk owns a bounded native projection of consecutive original records.
// Original batch/segment identity never changes; first is the original
// one-based ordinal, NOT a new batch's first ordinal.
type liveProjectionChunk struct{
 First int
 Evidence *sensorsor.Evidence
}

// prepareLiveRelational streams READY bytes once through the native
// projector. With emit, it retains only one bounded source window's
// projection, and returns whole-original metadata/times/count (no rows).
// A nil emitter is the existing full projection compatibility path; it
// avoids the raw payload allocation but is NOT bounded in projected rows.
// emit is synchronous and provisional: only a successful full source proof
// authorizes completion. Callers must rollback all SQL on any failure.
func prepareLiveRelational(ctx context.Context,directory,key string,sensor LiveSensor,independent bool,maxRecords,maxBytes int,emit func(liveProjectionChunk)error)(sensorsor.BatchSQL,error){
 var zero sensorsor.BatchSQL
 if ctx==nil||!safeID.MatchString(sensor.SensorID)||!uuidPattern.MatchString(sensor.SensorUUID){return zero,errors.New("C1 live: invalid registered sensor")}
 if emit!=nil&&(maxRecords<1||maxRecords>retainedProjectionMaxRecords||maxBytes<1||maxBytes>retainedProjectionMaxBytes){return zero,errors.New("C1 live: invalid projection window")}
 var validator v7.Validator
 var plan sensorsor.BatchSQL
 var projection *sensorsor.Evidence
 first,sourceBytes,total:=1,0,0
 var minAt,maxAt time.Time
 flush:=func()error{
  if projection==nil||projection.Count==0{return nil}
  if minAt.IsZero()||projection.First.Before(minAt){minAt=projection.First}
  if maxAt.IsZero()||projection.Last.After(maxAt){maxAt=projection.Last}
  total+=projection.Count
  if emit!=nil{
   if err:=emit(liveProjectionChunk{First:first,Evidence:projection});err!=nil{return err}
   first=total+1;sourceBytes=0
   projection=sensorsor.NewRelationalNative()
  }
  return nil
 }
 meta,err:=sensoringest.VisitReadyRecords(ctx,directory,key,func(meta sensoringest.ReadyReceipt,ordinal int,raw []byte)error{
  if projection==nil{
   var e error
   plan,e=liveOriginalPlan(meta,key,sensor);if e!=nil{return e}
   projection=sensorsor.NewRelationalNative()
  }
  if bytes.IndexByte(raw,'\r')>=0{return errors.New("C1 live relational: invalid record framing")}
  if emit!=nil{
   need:=len(raw)+1
   if need>maxBytes{return errors.New("C1 live: record exceeds projection source window")}
   if projection.Count>=maxRecords||need>maxBytes-sourceBytes{if e:=flush();e!=nil{return e}}
   sourceBytes+=need
  }
  if first+projection.Count!=ordinal{return errors.New("C1 live: source ordinal mismatch")}
  pc:=sensorsor.Context{SensorUUID:sensor.SensorUUID,BatchUUID:plan.BatchUUID,StartOrdinal:first}
  return appendLiveRecord(projection,pc,meta,ordinal,raw,sensor,independent,&validator)
 })
 if err!=nil{return zero,err}
 if err=flush();err!=nil{return zero,err}
 if total!=meta.RecordCount{return zero,errors.New("C1 live: projection record count mismatch")}
 // Both A and B recompute exact source timestamps from their own source
 // traversal; receiver metadata is provisional until independently proven.
 if meta.HasObservedRange()&&(!meta.FirstObservedAt.Equal(minAt)||!meta.LastObservedAt.Equal(maxAt)){return zero,errors.New("C1 live: receiver timestamp range differs from original")}
 if emit==nil{
  plan.Evidence=projection
 }else{
  plan.Evidence=sensorsor.NewRelationalNative()
  plan.Evidence.Count=total;plan.Evidence.First=minAt;plan.Evidence.Last=maxAt
 }
 if err=plan.Validate();err!=nil{return zero,err}
 return plan,nil
}

// Shared immutable metadata construction for streaming source consumers.
func liveOriginalPlan(meta sensoringest.ReadyReceipt,key string,sensor LiveSensor)(sensorsor.BatchSQL,error){
   if meta.SensorID!=sensor.SensorID||!localDigest(meta.SHA256){return sensorsor.BatchSQL{},errors.New("C1 live: custody identity mismatch")}
   version,e:=localSegmentVersion(meta.Stream,meta.SchemaVersion)
   if meta.Stream==sensoringest.Observations&&meta.SchemaVersion=="7"{version="7";e=nil}
   if e!=nil||version!=meta.SchemaVersion||(meta.Stream==sensoringest.Observations&&version!="6"&&version!="7"){return sensorsor.BatchSQL{},errors.New("C1 live: managed wire profile mismatch")}
   plan:=sensorsor.BatchSQL{
    SensorUUID:sensor.SensorUUID,SegmentUUID:sensorsor.ID("receiver-live-segment-v1",sensor.SensorUUID,string(meta.Stream),meta.SHA256),
    BatchUUID:sensorsor.ID("receiver-live-batch-v1",sensor.SensorUUID,string(meta.Stream),meta.BatchID),
    Stream:string(meta.Stream),WireBatchID:meta.BatchID,SchemaVersion:version,SegmentFilename:meta.SHA256+".ndjson",SegmentSHA:meta.SHA256,
    SegmentReference:"receiver-payload-sha256:"+meta.SHA256,SegmentBytes:int64(meta.PayloadBytes),SegmentRecords:int64(meta.RecordCount),
    SHA:meta.SHA256,Reference:receiverBatchReference(key),Bytes:meta.PayloadBytes,PreservedAt:meta.PreservedAt,
   }
 return plan,nil
}

func appendLiveRecord(e *sensorsor.Evidence,pc sensorsor.Context,meta sensoringest.ReadyReceipt,ordinal int,raw []byte,sensor LiveSensor,independent bool,validator *v7.Validator)error{
 if meta.Stream==sensoringest.Observations{
  switch meta.SchemaVersion{
  case "6":if independent{return e.AppendVerifiedV6Native(pc,int64(ordinal),raw,sensor.SensorID)};return e.AppendV6Native(pc,int64(ordinal),raw,sensor.SensorID)
  case "7":if independent{return e.AppendVerifiedV7Candidate(pc,int64(ordinal),raw,sensor.SensorID)};return e.AppendV7Candidate(pc,int64(ordinal),raw,sensor.SensorID,validator)
  default:return errors.New("C1 live: unsupported observation schema")
  }
 }
 return e.AppendValidatedNative(string(meta.Stream),pc,int64(ordinal),raw,sensor.SensorID)
}
