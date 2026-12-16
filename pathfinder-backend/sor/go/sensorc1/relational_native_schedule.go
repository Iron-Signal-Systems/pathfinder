package sensorc1

import(
 "context"
 "errors"
 "os"
 "path/filepath"
 "strings"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/jackc/pgx/v5"
)

// A committed native membership is the scheduling handoff from A to B.
// C additionally requires the exact B proof before occupying a worker.
// No queue, receipt, proof or SQL row is manufactured by discovery.
// One candidate per slot per round, sealed slots first, with the
// remaining record count and age breaking ties. Within a slot, finish
// the small outstanding originals before the large ones. No global
// drain barrier and no payload reads in discovery.
const nativeEligibleQuery=`
 WITH pending AS (
  SELECT b.custody_reference,m.slot_id,s.opened_at,
   s.state='sealed' AS sealed,
   row_number() OVER(PARTITION BY m.slot_id,m.generation ORDER BY m.source_records,m.batch_id) AS turn,
   sum(m.source_records) OVER(PARTITION BY m.slot_id,m.generation) AS remaining
  FROM pathfinder_slot_lab.member m
  JOIN pathfinder_slot_lab.slot s ON s.id=m.slot_id AND s.generation=m.generation
  JOIN pathfinder.sensor_batch b USING(batch_id)
  JOIN pathfinder_a_stage.batch_completion a USING(batch_id)
  WHERE m.native AND m.reclaimed_at IS NULL AND m.authorized_at IS NULL
   AND a.reclaimed_at IS NULL AND s.state IN('open','sealed')
   AND b.sensor_id::text=ANY($1::text[])
 )
 SELECT custody_reference FROM pending
 ORDER BY sealed DESC,turn,remaining,opened_at NULLS LAST,slot_id`

func nativeCandidateEligible(o LiveOptions,opts relationalDispatchOptions,key string)(bool,error){
 if o.Side!="b"&&o.Side!="c"{return false,errors.New("invalid native discovery side")}
 if !localDigest(key){return false,errors.New("invalid native discovery key")}
 // A shared fixture/other custody root may have committed membership
 // without a receipt here. As in READY discovery, only local originals
 // are candidates. Missing evidence never authorizes anything.
 i,e:=os.Lstat(filepath.Join(o.Directory,key+".ready.json"))
 if errors.Is(e,os.ErrNotExist){return false,nil}
 if e!=nil{return false,e}
 if !i.Mode().IsRegular(){return false,errors.New("invalid native READY entry")}
 meta,e:=sensoringest.ReadReadyReceipt(o.Directory,key)
 if errors.Is(e,os.ErrNotExist){
  if _,retired:=sensoringest.ReadRetiredReceipt(o.Directory,key);retired==nil{return false,nil}
 }
 if e!=nil{return false,e}
 if e=validateRetainedObservationVersion(meta);e!=nil{return false,e}
 marker,e:=liveMarker(o,meta);if e!=nil{return false,e}
 done,e:=liveDone(filepath.Join(o.StateDir,key+".done"),marker)
 if e!=nil||done{return false,e}
 if o.Side=="c"{
  if _,e=sensoringest.ReadCorrelationVerificationProof(opts.BRoot,key,meta);e!=nil{
   if errors.Is(e,os.ErrNotExist){return false,nil}
   return false,e
  }
 }
 return true,nil
}

func nativeEligibleKeys(ctx context.Context,conn *pgx.Conn,o LiveOptions,opts relationalDispatchOptions,state *liveContinuousState,limit int)([]string,error){
 if limit<1{return nil,nil}
 if conn==nil||state==nil||!o.validRoster(){return nil,errors.New("invalid native discovery")}
 roster:=make([]string,0,len(o.roster()))
 for _,s:=range o.roster(){roster=append(roster,s.SensorUUID)}
 rows,e:=conn.Query(ctx,nativeEligibleQuery,roster);if e!=nil{return nil,e}
 defer rows.Close()
 keys:=make([]string,0,limit)
 const prefix="receiver-ready:"
 for rows.Next(){
  var ref string
  if e=rows.Scan(&ref);e!=nil{return nil,e}
  key,ok:=strings.CutPrefix(ref,prefix)
  if !ok||!localDigest(key){return nil,errors.New("invalid native custody reference")}
  if state.owned(key){continue}
  eligible,e:=nativeCandidateEligible(o,opts,key);if e!=nil{return nil,e}
  if !eligible{continue}
  keys=append(keys,key)
  if len(keys)>=limit{break}
 }
 if e=rows.Err();e!=nil{return nil,e}
 return keys,nil
}

func runNativeEligibleLoop(ctx context.Context,o LiveOptions,opts relationalDispatchOptions,pool *livePool,conn *pgx.Conn,after func()error)error{
 state:=liveContinuousState{}
 var lastPrune time.Time
 for{
  if ctx.Err()!=nil{return nil}
  if pool.ctx.Err()!=nil{return context.Cause(pool.ctx)}
  if time.Since(lastPrune)>=liveReconcileInterval{
   if e:=pruneRetiredCheckpoints(o);e!=nil{return e}
   lastPrune=time.Now()
  }
  // Only enqueue enough work to fill the existing bounded channel.
  // Pending candidates that fail the predecessor gate consume no
  // worker, no queue entry and no adaptive growth credit.
  keys,e:=nativeEligibleKeys(pool.ctx,conn,o,opts,&state,cap(pool.jobs)-len(pool.jobs))
  if e!=nil{if ctx.Err()!=nil{return nil};return e}
  progress,e:=scanRetainedReady(o,pool,keys,false,&state)
  if o.Report!=nil{o.Report(progress)}
  if e!=nil{if ctx.Err()!=nil{return nil};return e}
  if after!=nil{if e=after();e!=nil{if ctx.Err()!=nil{return nil};return e}}
  timer:=time.NewTimer(time.Second)
  select{
  case <-pool.ctx.Done():timer.Stop();if ctx.Err()!=nil{return nil};return context.Cause(pool.ctx)
  case <-timer.C:
  }
 }
}
