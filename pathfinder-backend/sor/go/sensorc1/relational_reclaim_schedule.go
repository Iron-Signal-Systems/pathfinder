package sensorc1

import(
 "context"
 "errors"
 "os"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
)

// The partial A completion index is the pending-work inventory. Keep
// only one bounded page in RAM; durable reclaimed_at is the checkpoint.
// Restart may repeat discovery, never deletion of already reclaimed rows.
type relationalReclaimCursor struct{At time.Time;Batch string}
type relationalReclaimPass struct{Examined,Deferred,Completed,Records,Replayed int64}
type relationalReclaimItem struct{
 at time.Time
 batch,sensorUUID,stream,wire,reference string
 committed bool
}

// Scan a bounded page of pending A originals before joining metadata
// and C coverage. An unverified backlog must not make LIMIT scan an
// unbounded number of rows. Missing publication is a deferral, not a
// completion. Advance past deferred work; wrap to revisit it next sweep.
func(a *relationalAReclaimer)reclaimPass(ctx context.Context,o LiveOptions,opts relationalDispatchOptions,cursor *relationalReclaimCursor,limit int)(relationalReclaimPass,error){
 var result relationalReclaimPass
 if ctx==nil||a==nil||a.conn==nil||cursor==nil||limit<1||limit>10000||!o.validRoster(){return result,errors.New("invalid A reclamation pass")}
 if _,ok:=ctx.Deadline();!ok{return result,errors.New("bounded A reclamation context required")}
 if e:=sensoringest.CheckCorrelationPublicationRoots(opts.ReadyRoot,opts.BRoot,opts.CRoot,opts.Contract);e!=nil{return result,e}
 at,batch:=cursor.At,cursor.Batch
 if at.IsZero(){at=time.Unix(0,0).UTC();batch="00000000-0000-0000-0000-000000000000"}
 if !uuidPattern.MatchString(batch){return result,errors.New("invalid reclamation cursor")}
 rows,e:=a.conn.Query(ctx,`WITH pending AS MATERIALIZED (
 SELECT batch_id,committed_at FROM pathfinder_a_stage.batch_completion
 WHERE reclaimed_at IS NULL AND (committed_at,batch_id)>($1::timestamptz,$2::uuid)
 ORDER BY committed_at,batch_id LIMIT $3
 )
 SELECT p.committed_at,p.batch_id::text,b.sensor_id::text,b.stream,b.wire_batch_id,b.custody_reference,c.batch_id IS NOT NULL
 FROM pending p JOIN pathfinder.sensor_batch b USING(batch_id)
 LEFT JOIN pathfinder_c_retained.batch_completion c USING(batch_id)
 ORDER BY p.committed_at,p.batch_id`,at,batch,limit)
 if e!=nil{return result,e}
 page:=make([]relationalReclaimItem,0,limit)
 for rows.Next(){var item relationalReclaimItem
  if e=rows.Scan(&item.at,&item.batch,&item.sensorUUID,&item.stream,&item.wire,&item.reference,&item.committed);e!=nil{rows.Close();return result,e}
  page=append(page,item)
 }
 e=rows.Err();rows.Close();if e!=nil{return result,e}
 for _,item:=range page{
  if e=ctx.Err();e!=nil{return result,e}
  result.Examined++
  // Move only after successfully handling or explicitly deferring this
  // item. A failed pass can resume from the last good cursor.
  advance:=func(){cursor.At=item.at;cursor.Batch=item.batch}
  if !item.committed{result.Deferred++;advance();continue}
  var sensor LiveSensor;found:=false
  for _,s:=range o.roster(){if s.SensorUUID==item.sensorUUID{sensor=s;found=true;break}}
  if !found{return result,errors.New("pending reclamation sensor not registered in roster")}
  key,e:=sensoringest.ReadyKey(sensor.SensorID,sensoringest.Stream(item.stream),item.wire);if e!=nil{return result,e}
  if receiverBatchReference(key)!=item.reference{return result,errors.New("pending reclamation custody reference mismatch")}
  // A committed C transaction may not yet have published its proof.
  // Only missing C publication is deferred. Missing B or custody
  // after publication is an integrity error, not a successful cleanup.
  meta,e:=readReclaimReceipt(opts.ReadyRoot,key);if e!=nil{return result,e}
  if _,e=sensoringest.ReadCorrelationCompletion(opts.CRoot,key,meta,opts.Contract);e!=nil{
   if errors.Is(e,os.ErrNotExist){result.Deferred++;advance();continue}
   return result,e
  }
  cleaned,e:=a.reclaim(ctx,opts.ReadyRoot,opts.BRoot,opts.CRoot,key,opts.Contract,sensor);if e!=nil{return result,e}
  if cleaned.Replay{result.Replayed++}else{result.Completed++;result.Records+=cleaned.Removed}
  advance()
 }
 if len(page)<limit{*cursor=relationalReclaimCursor{}}
 return result,nil
}

// Internal maintenance loop. Single connection owner; no separate
// persistent queue or per-original state files. A and C need not wait
// for reclamation. The owner supplies a separately provisioned role.
func runRelationalReclaim(ctx context.Context,a *relationalAReclaimer,o LiveOptions,opts relationalDispatchOptions,limit int,passTimeout,poll time.Duration,report func(relationalReclaimPass))error{
 if ctx==nil||a==nil||a.conn==nil||o.Side!="reclaim"||o.Authorization!=CloneWriteAuthorization||!o.Relational||!o.validRoster()||limit<1||limit>10000||passTimeout<=0||passTimeout>5*time.Minute||poll<time.Second||poll>time.Minute{return errors.New("invalid A reclamation scheduler")}
 var role,contract string
 if e:=a.conn.QueryRow(ctx,"SELECT current_user,pathfinder_c_retained.retained_contract()").Scan(&role,&contract);e!=nil{return e}
 if role!=o.Role||contract!=opts.Contract{return errors.New("A reclamation scheduler identity mismatch")}
 if _,e:=liveRegister(ctx,o,a.conn.QueryRow);e!=nil{return e}
 cursor:=relationalReclaimCursor{}
 for ctx.Err()==nil{
  pass,cancel:=context.WithTimeout(ctx,passTimeout)
  result,e:=a.reclaimPass(pass,o,opts,&cursor,limit);cancel()
  if report!=nil{report(result)}
  if ctx.Err()!=nil{return nil}
  // A pass deadline leaves the current original uncommitted and
  // preserves its cursor for retry. Other errors require supervision.
  if e!=nil&&!errors.Is(e,context.DeadlineExceeded){return e}
  timer:=time.NewTimer(poll)
  select{case <-ctx.Done():timer.Stop();return nil;case <-timer.C:}
 }
 return nil
}
