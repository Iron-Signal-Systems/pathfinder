package sensorc1

import (
 "context"
 "errors"
 "fmt"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "github.com/jackc/pgx/v5"
)

// Predecessor streaming SQL transaction and COPY adapter, exercised only
// by isolated regression tests. Shared bounded COPY stays in normal source.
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

