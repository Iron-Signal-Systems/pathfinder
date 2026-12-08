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
  }else if sensoringest.IsWireless(meta.Stream){
   r,e:=sensoringest.ValidateWireless(meta.Stream,raw,sensor.SensorID);if e!=nil{return e};at=r.ObservedAt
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

// The live relational writer owns exactly one original transaction.
// Projection units are provisional and do not become independent batches.
// Existing bulk helpers retain identical lock, inspection, registration,
// completion and notification semantics. No completion precedes final
// source proof, and any later error rolls back all earlier COPY units.
var errLiveOriginalConflict=errors.New("C1 live: original metadata conflict")

func(w *LocalPGWriter) commitLiveRelational(ctx context.Context,directory,key string,sensor LiveSensor,maxRecords,maxBytes int)(result localBulkCommitResult,err error){
 if w==nil||w.conn==nil||!w.relational||ctx==nil||maxRecords<1||maxRecords>liveProjectionRecords||maxBytes<1||maxBytes>liveProjectionSourceBytes{return result,errors.New("C1 live: invalid streaming writer")}
 summaryStart:=time.Now()
 meta,err:=sensoringest.ReadReadyReceipt(directory,key);if err!=nil{return result,err}
 var plan sensorsor.BatchSQL
 if meta.HasObservedRange(){
  plan,err=liveOriginalPlan(meta,key,sensor);if err!=nil{return result,err}
  plan.Evidence=sensorsor.NewRelationalNative()
  plan.Evidence.Count=meta.RecordCount;plan.Evidence.First=meta.FirstObservedAt;plan.Evidence.Last=meta.LastObservedAt
  if err=plan.Validate();err!=nil{return result,err}
 }else{
  // Historical receipts do not contain the range. Retain exact proof.
  plan,err=summarizeLiveOriginal(ctx,directory,key,sensor);if err!=nil{return result,err}
 }
 var gate *liveControlGate
 var radio *wirelessSQLContract
 if sensoringest.IsWireless(meta.Stream){
  radio,err=prepareWirelessSQL(ctx,w.conn,string(meta.Stream),true);if err!=nil{return result,err}
  var available bool
  if err=w.conn.QueryRow(ctx,"SELECT pathfinder.request_sensor_wireless_days($1,$2,$3)",string(meta.Stream),plan.Evidence.First,plan.Evidence.Last).Scan(&available);err!=nil{return result,err}
  if !available{return result,errWirelessPartitionPending}
 }
 var v7writer *candidateV7Writer
 if plan.SchemaVersion=="7"{v7writer,err=prepareCandidateV7Writer(ctx,w);if err!=nil{return result,err};gate=newLiveControlGate()}
 result.SourceSummaryTime=time.Since(summaryStart)
 plans:=[]sensorsor.BatchSQL{plan}
 transactionStart:=time.Now()
 tx,err:=w.conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.ReadCommitted});if err!=nil{return result,err}
 defer tx.Rollback(context.Background())
 began:=time.Now()
 if err=lockBulkOriginals(ctx,tx,plans);err!=nil{return result,err}
 states,segmentPresent,err:=inspectBulkOriginals(ctx,tx,plans);if err!=nil{return result,err}
 result.InspectTime=time.Since(began)
 switch states[0]{
 case SQLComplete:
  // A never rewrites complete evidence. On replay with a receiver summary,
  // independently prove the original bytes and timestamps before success.
  if meta.HasObservedRange(){
   proof, e:=summarizeLiveOriginal(ctx,directory,key,sensor);if e!=nil{return result,e}
   if !sameLiveOriginalSummary(plan,proof){return result,errors.New("C1 live: replay summary differs from original")}
  }
  // B independently checks SQL rows.
  if err=tx.Commit(ctx);err!=nil{return localBulkCommitResult{},err}
  result.ReplayedBatches=1;result.ReplayedRecords=int64(plan.Evidence.Count)
  result.TransactionTime=time.Since(transactionStart)
  return result,nil
 case SQLNew:
 case SQLConflict:return result,fmt.Errorf("%w: %s",errLiveOriginalConflict,plan.BatchUUID)
 default:return result,fmt.Errorf("C1 live: refuse %s original %s",states[0],plan.BatchUUID)
 }
 began=time.Now()
 if !segmentPresent{if err=registerBulkSegment(ctx,tx,plan);err!=nil{return result,err}}
 if err=registerBulkBatches(ctx,tx,plans);err!=nil{return result,err}
 result.MetadataTime=time.Since(began)
 result.CopyTables=make(map[string]localBulkTableMetrics)
 next:=1
 projectionStart:=time.Now()
 var callbackTime time.Duration
 actual,err:=prepareLiveRelational(ctx,directory,key,sensor,false,maxRecords,maxBytes,func(chunk liveProjectionChunk)error{
  callbackStart:=time.Now()
  defer func(){callbackTime+=time.Since(callbackStart)}()
  result.ProjectionWindows++
  if chunk.First!=next{return errors.New("C1 live: COPY ordinal discontinuity")}
  part:=plan;part.Evidence=chunk.Evidence
  if v7writer!=nil{
   if e:=v7writer.validateWindow(chunk.Evidence);e!=nil{return e}
   ready,e:=gate.check(ctx,tx,chunk.Evidence);if e!=nil{return e}
   if !ready{next+=chunk.Evidence.Count;return nil}
   if e:=copyProjectionTables(ctx,tx,chunk.Evidence,&result,v7writer.order,v7writer.types);e!=nil{return e}
  }else if radio!=nil{
   if e:=radio.validateWindow(chunk.Evidence);e!=nil{return e}
   if e:=copyProjectionTables(ctx,tx,chunk.Evidence,&result,[]string{radio.table},radio.types);e!=nil{return e}
  }else{
   if e:=w.validateBulkOriginal(part);e!=nil{return e}
   if e:=w.copyLiveProjection(ctx,tx,chunk.Evidence,&result);e!=nil{return e}
  }
  next+=chunk.Evidence.Count
  return nil
 })
 result.SourceProjectionTime=time.Since(projectionStart)-callbackTime
 result.CopyPreparationTime=callbackTime-result.CopyTime
 if err!=nil{return result,err}
 if !sameLiveOriginalSummary(plan,actual)||next!=plan.Evidence.Count+1{return result,errors.New("C1 live: original differs from batch metadata")}
 if gate!=nil{if err=gate.request(ctx,tx,w.conn);err!=nil{return result,err}}
 began=time.Now()
 if err=completeBulkBatches(ctx,tx,plans);err!=nil{return result,err}
 result.CompletionTime=time.Since(began)
 began=time.Now()
 if err=tx.Commit(ctx);err!=nil{return localBulkCommitResult{},fmt.Errorf("C1 live: commit uncertain; reconcile original: %w",err)}
 result.CommitTime=time.Since(began);result.TransactionTime=time.Since(transactionStart)
 result.NewBatches=1;result.NewRecords=int64(plan.Evidence.Count)
 return result,nil
}

// Parent tables precede their children within each independent source
// window. COPY is further bounded by 4096 rows and 16 MiB estimates.
// All caches and projected row ownership end with this window.
func(w *LocalPGWriter) copyLiveProjection(ctx context.Context,tx pgx.Tx,evidence *sensorsor.Evidence,result *localBulkCommitResult)error{
 return copyProjectionTables(ctx,tx,evidence,result,localOrder(true),w.types)
}

// Reuse the same bounded binary COPY implementation for the candidate
// protocol roster; callers select and validate the roster before COPY.
func copyProjectionTables(ctx context.Context,tx pgx.Tx,evidence *sensorsor.Evidence,result *localBulkCommitResult,order []string,types map[string][]uint32)error{
 cache:=make(localValueCache)
 for _,name:=range order{
  table:=evidence.Tables[name];if table==nil{continue}
  oids:=types[name];vals:=make([]any,len(oids))
  for start:=0;start<table.RowCount();{
   end,size,err:=localCopyChunkEnd(table,start);if err!=nil{return err}
   if end<=start{return errors.New("C1 live: empty COPY unit")}
   began:=time.Now()
   n,err:=tx.CopyFrom(ctx,pgx.Identifier{"pathfinder",name},table.Names,pgx.CopyFromSlice(end-start,func(i int)([]any,error){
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
