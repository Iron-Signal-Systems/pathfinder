package sensorc1

import (
 "context"
 "errors"
 "fmt"
 "net"
 "os"
 "strings"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/jackc/pgx/v5/pgconn"
)

// Only one dispatcher owns the bounded cursor. Durable reclaimed_at
// remains the checkpoint; a page is never redispatched while in flight.
type relationalReclaimCursor struct{At time.Time;Batch string}
type relationalReclaimPass struct{Examined,Deferred,Completed,Records,Replayed int64}
type relationalReclaimItem struct{
 at time.Time
 batch,sensorUUID,stream,wire,reference string
 committed bool
}
type reclaimConnectionFactory func(context.Context)(*relationalAReclaimer,error)

func(a *relationalAReclaimer)reclaimPage(ctx context.Context,cursor *relationalReclaimCursor,limit int)([]relationalReclaimItem,error){
 if ctx==nil||a==nil||a.conn==nil||cursor==nil||limit<1||limit>10000{return nil,errors.New("invalid A reclamation discovery")}
 at,batch:=cursor.At,cursor.Batch
 if at.IsZero(){at=time.Unix(0,0).UTC();batch="00000000-0000-0000-0000-000000000000"}
 if !uuidPattern.MatchString(batch){return nil,errors.New("invalid reclamation cursor")}
 query:=`WITH pending AS MATERIALIZED (
 SELECT batch_id,committed_at FROM pathfinder_a_stage.batch_completion
 WHERE reclaimed_at IS NULL AND (committed_at,batch_id)>($1::timestamptz,$2::uuid)
 ORDER BY committed_at,batch_id LIMIT $3
 )
 SELECT p.committed_at,p.batch_id::text,b.sensor_id::text,b.stream,b.wire_batch_id,b.custody_reference,c.batch_id IS NOT NULL
 FROM pending p JOIN pathfinder.sensor_batch b USING(batch_id)
 LEFT JOIN pathfinder_c_retained.batch_completion c USING(batch_id)
 ORDER BY p.committed_at,p.batch_id`
 if a.slotLedger{query=strings.Replace(query,"WHERE reclaimed_at IS NULL AND","WHERE reclaimed_at IS NULL AND NOT EXISTS(SELECT 1 FROM pathfinder_slot_lab.member m WHERE m.batch_id=pathfinder_a_stage.batch_completion.batch_id AND m.native) AND",1)}
 rows,e:=a.conn.Query(ctx,query,at,batch,limit)
 if e!=nil{return nil,e}
 page:=make([]relationalReclaimItem,0,limit)
 for rows.Next(){var item relationalReclaimItem
  if e=rows.Scan(&item.at,&item.batch,&item.sensorUUID,&item.stream,&item.wire,&item.reference,&item.committed);e!=nil{rows.Close();return nil,e}
  page=append(page,item)
 }
 e=rows.Err();rows.Close();if e!=nil{return nil,e}

 return page,nil
}

func(a *relationalAReclaimer)reclaimItem(ctx context.Context,o LiveOptions,opts relationalDispatchOptions,item relationalReclaimItem)(relationalReclaimPass,error){
 result:=relationalReclaimPass{Examined:1}
 if !item.committed{result.Deferred++;return result,nil}
 var sensor LiveSensor;found:=false
 for _,s:=range o.roster(){if s.SensorUUID==item.sensorUUID{sensor=s;found=true;break}}
 if !found{return result,errors.New("pending reclamation sensor not registered in roster")}
 key,e:=sensoringest.ReadyKey(sensor.SensorID,sensoringest.Stream(item.stream),item.wire);if e!=nil{return result,e}
 if receiverBatchReference(key)!=item.reference{return result,errors.New("pending reclamation custody reference mismatch")}
 // C SQL alone is not authority. The exact B and C files and SQL
 // coverage are still required by reclaim(), under the original lock.
 meta,e:=readReclaimReceipt(opts.ReadyRoot,key);if e!=nil{return result,e}
 if _,e=sensoringest.ReadCorrelationCompletion(opts.CRoot,key,meta,opts.Contract);e!=nil{
  if errors.Is(e,os.ErrNotExist){result.Deferred++;return result,nil}
  return result,e
 }
 cleaned,e:=a.reclaim(ctx,opts.ReadyRoot,opts.BRoot,opts.CRoot,key,opts.Contract,sensor);if e!=nil{return result,e}
 if cleaned.Replay{result.Replayed++}else{result.Completed++;result.Records+=cleaned.Removed}
 return result,nil
}

// Only recognized transport faults and deadlines permit rediscovery.
// SQL constraint, proof, identity and count errors remain fatal.
func reclaimTransient(err error)bool{
 if err==nil{return false}
 if errors.Is(err,context.DeadlineExceeded){return true}
 var sql *pgconn.PgError
 if errors.As(err,&sql){return strings.HasPrefix(sql.Code,"08")||sql.Code=="57P01"||sql.Code=="57P02"||sql.Code=="57P03"}
 var n net.Error
 return pgconn.SafeToRetry(err)||errors.As(err,&n)
}
// A simultaneous deadline must not turn an unrelated proof/SQL error
// into a retry. Only an explicit query cancellation is deadline-scoped.
func reclaimRetryable(err error,deadline bool)bool{
 if reclaimTransient(err){return true}
 if !deadline{return false}
 var sql *pgconn.PgError
 return errors.Is(err,context.Canceled)||(errors.As(err,&sql)&&sql.Code=="57014")
}
func closeReclaimConnection(a *relationalAReclaimer){
 if a!=nil&&a.conn!=nil{ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel();_ = a.conn.Close(ctx)}
}
type adaptiveReclaimWorker struct{
 a *relationalAReclaimer
 open reclaimConnectionFactory
}
func(w *adaptiveReclaimWorker)close(){closeReclaimConnection(w.a);w.a=nil}
// livePool owns the scheduling/connection lifetime; reclaim jobs use
// the typed item path, not READY discovery or a stage checkpoint file.
func(w *adaptiveReclaimWorker)process(context.Context,string,sensoringest.ReadyReceipt)(bool,error){
 return false,errors.New("reclaim worker requires SQL discovery item")
}
func(w *adaptiveReclaimWorker)run(ctx context.Context,o LiveOptions,opts relationalDispatchOptions,item relationalReclaimItem,timeout time.Duration)(relationalReclaimPass,error){
 deferred:=relationalReclaimPass{Examined:1,Deferred:1}
 if !item.committed{return deferred,nil}
 task,cancel:=context.WithTimeout(ctx,timeout);defer cancel()
 if w.a!=nil&&w.a.conn.IsClosed(){w.close()}
 if w.a==nil{
  a,e:=w.open(task);if e!=nil{
   if reclaimRetryable(e,errors.Is(task.Err(),context.DeadlineExceeded)){return deferred,nil}
   return relationalReclaimPass{},e
  };w.a=a
 }
 result,e:=w.a.reclaimItem(task,o,opts,item)
 if e!=nil&&(reclaimRetryable(e,errors.Is(task.Err(),context.DeadlineExceeded))){
  // An ambiguous commit is never assumed successful. Discard the
  // connection and rediscover from durable reclaimed_at on the next
  // sweep; if committed, the item is no longer pending.
  w.close()
  return deferred,nil
 }
 return result,e
}

type reclaimPageResult struct{pass relationalReclaimPass;err error}
func dispatchReclaimPage(pool *livePool,page []relationalReclaimItem,run func(liveWorker,relationalReclaimItem)(relationalReclaimPass,error))(relationalReclaimPass,error){
 var total relationalReclaimPass
 results:=make(chan reclaimPageResult,len(page))
 for _,item:=range page{
  if !item.committed{total.Examined++;total.Deferred++;continue}
  item:=item
  select{
  case pool.jobs<-func(w liveWorker){
   if pool.ctx.Err()!=nil{results<-reclaimPageResult{err:context.Cause(pool.ctx)};return}
   p,e:=run(w,item)
   if e==nil&&p.Completed>0{pool.records.Add(p.Records);pool.units.Add(p.Completed)}
   results<-reclaimPageResult{pass:p,err:e}
   if e!=nil{pool.cancel(e)}
  }:
  case <-pool.ctx.Done():return total,context.Cause(pool.ctx)
  }
 }
 count:=len(page)-int(total.Deferred)
 for i:=0;i<count;i++{
  select{
  case r:=<-results:
   total.Examined+=r.pass.Examined;total.Deferred+=r.pass.Deferred;total.Completed+=r.pass.Completed;total.Records+=r.pass.Records;total.Replayed+=r.pass.Replayed
   if r.err!=nil{return total,r.err}
  case <-pool.ctx.Done():return total,context.Cause(pool.ctx)
  }
 }
 return total,nil
}

// Same CPU/throughput adaptive controller as A/B/C. The scanner owns
// one additional read connection. Each deletion worker owns a distinct
// validated session. No per-page sleep while traversing a full page;
// pause at sweep end so missing proof or an outage cannot spin.
func runAdaptiveRelationalReclaim(ctx context.Context,o LiveOptions,opts relationalDispatchOptions,limit int,timeout time.Duration,open reclaimConnectionFactory,report func(relationalReclaimPass))error{
 min,max,valid:=liveWorkerBounds(o)
 if ctx==nil||!valid||open==nil||o.Side!="reclaim"||o.Authorization!=CloneWriteAuthorization||!o.Relational||!o.validRoster()||limit<1||limit>10000||timeout<=0||timeout>5*time.Minute||o.PollInterval<time.Second||o.PollInterval>time.Minute{return errors.New("invalid adaptive reclamation scheduler")}
 if e:=sensoringest.CheckCorrelationPublicationRoots(opts.ReadyRoot,opts.BRoot,opts.CRoot,opts.Contract);e!=nil{return e}
 var scanner *relationalAReclaimer
 defer func(){closeReclaimConnection(scanner)}()
 pool:=newLivePool(ctx,min,max,&adaptiveReclaimWorker{open:open},func(context.Context)(liveWorker,error){return &adaptiveReclaimWorker{open:open},nil},o.Side)
 defer pool.close()
 cursor:=relationalReclaimCursor{}
 nativeCursor:=slotLabReclaimCursor{}
 wait:=func()error{
  t:=time.NewTimer(o.PollInterval);defer t.Stop()
  select{case <-pool.ctx.Done():return context.Cause(pool.ctx);case <-t.C:return nil}
 }
 for ctx.Err()==nil{
  if pool.ctx.Err()!=nil{return context.Cause(pool.ctx)}
  scanCtx,cancel:=context.WithTimeout(pool.ctx,timeout)
  var e error
  if scanner==nil{scanner,e=open(scanCtx)}
  var page []relationalReclaimItem
  var native slotLabReclaimProgress
  if e==nil&&scanner.slotLedger{
   // Same controller and scanner connection; native work runs even
   // during a legacy backlog. No additional service or polling loop.
   e=manageNativeSlots(scanCtx,scanner.conn,0,0)
   if e==nil{native,e=reclaimSlotLabPage(scanCtx,scanner.conn,o,opts,&nativeCursor,limit)}
   if native.Examined>0||native.Slots>0{fmt.Printf("PATHFINDER_RETAINED_SLOT_RECLAIM examined=%d authorized=%d deferred=%d slots=%d records=%d\n",native.Examined,native.Authorized,native.Deferred,native.Slots,native.Records)}
  }
  if e==nil{page,e=scanner.reclaimPage(scanCtx,&cursor,limit)}
  deadline:=errors.Is(scanCtx.Err(),context.DeadlineExceeded);cancel()
  if e!=nil{
   if ctx.Err()!=nil{return nil}
   if !reclaimRetryable(e,deadline){return e}
   closeReclaimConnection(scanner);scanner=nil
   fmt.Println("PATHFINDER_RETAINED_RECLAIM discovery_retry=true")
   if e=wait();e!=nil{if ctx.Err()!=nil{return nil};return e};continue
  }
  pass,e:=dispatchReclaimPage(pool,page,func(w liveWorker,item relationalReclaimItem)(relationalReclaimPass,error){
   return w.(*adaptiveReclaimWorker).run(pool.ctx,o,opts,item,timeout)
  })
  if report!=nil{report(pass)}
  if e!=nil{if ctx.Err()!=nil{return nil};return e}
  if len(page)==limit{
   last:=page[len(page)-1];cursor=relationalReclaimCursor{At:last.at,Batch:last.batch}
   continue
  }
  cursor=relationalReclaimCursor{}
  if native.Examined==int64(limit){continue}
  if e=wait();e!=nil{if ctx.Err()!=nil{return nil};return e}
 }
 return nil
}

// Single-page reference path retained for the exact existing PostgreSQL
// lifecycle regression. Production dispatch uses the adaptive pool.
func(a *relationalAReclaimer)reclaimPass(ctx context.Context,o LiveOptions,opts relationalDispatchOptions,cursor *relationalReclaimCursor,limit int)(relationalReclaimPass,error){
 var total relationalReclaimPass
 if ctx==nil||!o.validRoster(){return total,errors.New("invalid A reclamation pass")}
 if _,ok:=ctx.Deadline();!ok{return total,errors.New("bounded A reclamation context required")}
 if e:=sensoringest.CheckCorrelationPublicationRoots(opts.ReadyRoot,opts.BRoot,opts.CRoot,opts.Contract);e!=nil{return total,e}
 page,e:=a.reclaimPage(ctx,cursor,limit);if e!=nil{return total,e}
 for _,item:=range page{
  p,e:=a.reclaimItem(ctx,o,opts,item);if e!=nil{return total,e}
  total.Examined+=p.Examined;total.Deferred+=p.Deferred;total.Completed+=p.Completed;total.Records+=p.Records;total.Replayed+=p.Replayed
  *cursor=relationalReclaimCursor{At:item.at,Batch:item.batch}
 }
 if len(page)<limit{*cursor=relationalReclaimCursor{}}
 return total,nil
}
