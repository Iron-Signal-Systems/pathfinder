package sensorc1

import(
 "context"
 "encoding/json"
 "errors"
 "fmt"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "github.com/jackc/pgx/v5"
)

// The immutable batch row must be inserted before evidence (foreign keys),
// and includes exact first/last observation times. Do a bounded metadata
// pre-read, not a second typed projection. The write pass independently
// proves source hash and recomputes the times before committing.
func summarizeLiveOriginal(ctx context.Context,directory,key string,sensor LiveSensor)(sensorsor.BatchSQL,error){
 var zero,plan sensorsor.BatchSQL
 if ctx==nil||!safeID.MatchString(sensor.SensorID)||!uuidPattern.MatchString(sensor.SensorUUID){return zero,errors.New("C1 live: invalid registered sensor")}
 summary:=sensorsor.NewRelationalNative()
 _,err:=sensoringest.VisitReadyRecords(ctx,directory,key,func(meta sensoringest.ReadyReceipt,ordinal int,raw []byte)error{
  if ordinal==1{
   var e error
   plan,e=liveOriginalPlan(meta,key,sensor);if e!=nil{return e}
  }
  var at time.Time
  if meta.Stream==sensoringest.Observations{
   var h struct{TimestampNS *int64 `json:"timestamp_ns"`}
   if e:=json.Unmarshal(raw,&h);e!=nil||h.TimestampNS==nil{return errors.New("C1 live: missing V6 timestamp")}
   at=time.Unix(0,*h.TimestampNS).UTC()
  }else{
   var h struct{ObservedAt string `json:"observed_at"`}
   if e:=json.Unmarshal(raw,&h);e!=nil{return e}
   var e error
   at,e=time.Parse(time.RFC3339Nano,h.ObservedAt);if e!=nil||at.IsZero(){return errors.New("C1 live: invalid source timestamp")}
   at=at.UTC()
  }
  if summary.Count==0||at.Before(summary.First){summary.First=at}
  if summary.Count==0||at.After(summary.Last){summary.Last=at}
  summary.Count++
  return nil
 })
 if err!=nil{return zero,err}
 plan.Evidence=summary
 if err=plan.Validate();err!=nil{return zero,err}
 return plan,nil
}
func sameLiveOriginalSummary(a,b sensorsor.BatchSQL)bool{
 if a.Evidence==nil||b.Evidence==nil||a.Evidence.Count!=b.Evidence.Count||!a.Evidence.First.Equal(b.Evidence.First)||!a.Evidence.Last.Equal(b.Evidence.Last){return false}
 a.Evidence=nil;b.Evidence=nil
 return a==b
}

// A conflicting original is not an acceptable replay. Keep this distinct
// from deferral and the admission-floor disposition.
var errLiveOriginalConflict=errors.New("C1 live: original metadata conflict")

// Reuse the same bounded binary COPY implementation for the candidate
// protocol roster; callers select and validate the roster before COPY.
func copyProjectionTables(ctx context.Context,tx pgx.Tx,evidence *sensorsor.Evidence,result *localBulkCommitResult,order []string,types map[string][]uint32)error{
 return copyProjectionTablesInto(ctx,tx,evidence,result,order,types,"pathfinder")
}

func copyProjectionTablesInto(ctx context.Context,tx pgx.Tx,evidence *sensorsor.Evidence,result *localBulkCommitResult,order []string,types map[string][]uint32,target string)error{
 if target!="pathfinder"&&target!="pathfinder_a_stage"&&!validSlotLabSchema(target){return errors.New("invalid COPY schema")}
 cache:=make(localValueCache)
 for _,name:=range order{
  table:=evidence.Tables[name];if table==nil{continue}
  oids:=types[name];vals:=make([]any,len(oids))
  for start:=0;start<table.RowCount();{
   end,size,err:=localCopyChunkEnd(table,start);if err!=nil{return err}
   if end<=start{return errors.New("C1 live: empty COPY unit")}
   began:=time.Now()
   n,err:=tx.CopyFrom(ctx,pgx.Identifier{target,name},table.Names,pgx.CopyFromSlice(end-start,func(i int)([]any,error){
    row:=table.NativeRows[start+i]
    if len(row)!=len(oids){return nil,errors.New("C1 live: native row width mismatch")}
    for j,cell:=range row{
     v,e:=localNativeCopyValue(cache,oids[j],cell,true);if e!=nil{return nil,fmt.Errorf("%s.%s: %w",name,table.Names[j],e)}
     vals[j]=v
    }
    return vals,nil
   }))
   elapsed:=time.Since(began);result.CopyTime+=elapsed
   if err!=nil{return err}
   if n!=int64(end-start){return errors.New("C1 live: short binary COPY")}
   result.CopyCalls++;result.EvidenceRows+=n;result.CopyBytes+=int64(size)
   m:=result.CopyTables[name];m.Rows+=n;m.Calls++;m.Bytes+=int64(size);m.Time+=elapsed;result.CopyTables[name]=m
   start=end
  }
 }
 return nil
}
