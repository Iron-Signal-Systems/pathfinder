package sensorc1

import (
 "context"
 "errors"
 "fmt"
 "os"
 "path/filepath"
 "strconv"
 "strings"
 "sync/atomic"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 "github.com/jackc/pgx/v5"
)

// Run only on the disposable CI database. This exercises the actual
// READY scanners, worker pools and native release controller together.
// It measures backend drain, NOT receiver network or capture throughput.
// Never claim the hardware target from a shared CI runner.
func TestRelationalSlotConcurrentPostgres(t *testing.T){
 dsn:=os.Getenv("PF_A_STAGE_DSN");if dsn==""||os.Getenv("PF_A_SLOT_LAB")!="1"{t.Skip("disposable slot fixture required")}
 batches,records:=24,2048
 if s:=os.Getenv("PF_SLOT_BENCH_BATCHES");s!=""{n,e:=strconv.Atoi(s);if e!=nil||n<24||n>4096{t.Fatal("invalid benchmark batches")};batches=n}
 if s:=os.Getenv("PF_SLOT_BENCH_RECORDS");s!=""{n,e:=strconv.Atoi(s);if e!=nil||n<1024||n>32768{t.Fatal("invalid benchmark records")};records=n}
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Minute);defer cancel()
 admin,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer admin.Close(context.Background())
 sensor:=LiveSensor{SensorID:"slot-concurrent-fixture",SensorUUID:"00000000-0000-0000-0000-000000000399"}
 var pending int
 if e=admin.QueryRow(ctx,"SELECT count(*) FROM pathfinder_slot_lab.member WHERE native AND reclaimed_at IS NULL").Scan(&pending);e!=nil||pending!=0{t.Fatal("benchmark requires settled prior native fixtures",pending,e)}
 if _,e=admin.Exec(ctx,"INSERT INTO pathfinder.sensor(sensor_id,sensor_key,sensor_type,display_name) VALUES($1::uuid,$2,'fixture','Slot concurrent fixture')",sensor.SensorUUID,sensor.SensorID);e!=nil{t.Fatal(e)}
 day:=time.Date(2026,12,12,0,0,0,0,time.UTC)
 provisionObservationFixture(t,ctx,admin,day)
 ready,broot,croot:=t.TempDir(),t.TempDir(),t.TempDir()
 for _,p:=range []string{ready,broot,croot}{if e=os.Chmod(p,0750);e!=nil{t.Fatal(e)}}
 store,e:=sensoringest.OpenReadyCustodyV7(ready);if e!=nil{t.Fatal(e)}
 var contract string
 if e=admin.QueryRow(ctx,"SELECT pathfinder_c_retained.retained_contract()").Scan(&contract);e!=nil{t.Fatal(e)}
 if e=store.EnableCorrelationRetirementCandidate(sensoringest.CorrelationRetirementConfig{BRoot:broot,CRoot:croot,ContractSHA256:contract});e!=nil{t.Fatal(e)}
 // Deterministic mixture of repeated flow facts and individually
 // retained DNS evidence. Distinct originals, not duplicate replays.
 for i:=0;i<batches;i++{
  o:=v5.New();o.SensorID=sensor.SensorID;o.Observed.Network.Protocol="udp";o.Observed.Network.Family="ipv4";o.Observed.Network.SourceIP="192.0.2.61";o.Observed.Network.DestinationIP="192.0.2.62";o.Observed.Transport.SourcePort=uint16(20000+i);o.Observed.Transport.DestinationPort=53
  var payload []byte
  for j:=0;j<records;j++{
   o.ObservedAt=day.Add(time.Duration(i*records+j)*time.Microsecond)
   if j%16==0{o.Observed.DNS.Questions=[]v5.DNSQuestion{{Name:"slot-bench.invalid",Type:"A"}}}else{o.Observed.DNS.Questions=nil}
   raw,x:=retainedFixtureV7(o);if x!=nil{t.Fatal(x)};payload=append(payload,raw...);payload=append(payload,'\n')
  }
  batch:=sensoringest.Batch{SensorID:sensor.SensorID,Stream:sensoringest.Observations,SchemaVersion:"7",BatchID:fmt.Sprintf("slot-concurrent-%06d",i),Payload:payload}
  if _,e=preserveRetainedObservationFixture(ctx,store,batch);e!=nil{t.Fatal(e)}
 }
 // READY files, not the advisory hint index or an archive roster,
 // must be sufficient for native A discovery after restart.
 if e=os.Remove(filepath.Join(ready,sensoringest.ReadyHintFilename));e!=nil&&!os.IsNotExist(e){t.Fatal(e)}
 opts:=relationalDispatchOptions{ReadyRoot:ready,BRoot:broot,CRoot:croot,Contract:contract,MaxRecords:4096,MaxBytes:liveProjectionSourceBytes,WirelessRecords:1024}
 total:=int64(batches)*int64(records)
 var lsn string
 if e=admin.QueryRow(ctx,"SELECT pg_current_wal_insert_lsn()::text").Scan(&lsn);e!=nil{t.Fatal(e)}
 type sample struct{a,c,reclaimed,bytes,wal,active,open,sealed,free int64}
 measure:=func()(s sample,e error){
  e=admin.QueryRow(ctx,`SELECT
  (SELECT coalesce(sum(a.source_records),0) FROM pathfinder_a_stage.batch_completion a JOIN pathfinder.sensor_batch b USING(batch_id) WHERE b.sensor_id=$1::uuid),
  (SELECT coalesce(sum(c.source_records),0) FROM pathfinder_c_retained.batch_completion c JOIN pathfinder.sensor_batch b USING(batch_id) WHERE b.sensor_id=$1::uuid),
  (SELECT coalesce(sum(m.source_records),0) FROM pathfinder_slot_lab.member m JOIN pathfinder.sensor_batch b USING(batch_id) WHERE b.sensor_id=$1::uuid AND m.reclaimed_at IS NOT NULL),
  (SELECT coalesce(sum(pg_total_relation_size(c.oid)),0) FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname ~ '^pathfinder_slot_lab_[0-9]+$' AND c.relkind='r'),
  pg_wal_lsn_diff(pg_current_wal_insert_lsn(),$2::pg_lsn)::bigint,
  (SELECT count(*) FROM pathfinder_slot_lab.slot WHERE enabled),
  (SELECT count(*) FROM pathfinder_slot_lab.slot WHERE enabled AND state='open'),
  (SELECT count(*) FROM pathfinder_slot_lab.slot WHERE enabled AND state='sealed'),
  (SELECT count(*) FROM pathfinder_slot_lab.slot WHERE enabled AND state='free')`,sensor.SensorUUID,lsn).Scan(&s.a,&s.c,&s.reclaimed,&s.bytes,&s.wal,&s.active,&s.open,&s.sealed,&s.free)
  return
 }
 before,e:=measure();if e!=nil{t.Fatal(e)}
 run,stop:=context.WithCancel(ctx)
 results:=make(chan error,4)
 var verified atomic.Int64
 states:=map[string]string{}
 options:=func(side,state string)LiveOptions{
  return LiveOptions{Directory:ready,StateDir:state,Side:side,Role:"pf_retained_"+side,Authorization:CloneWriteAuthorization,Relational:true,V7Admission:true,WirelessAdmission:true,Sensor:sensor,MinWorkers:2,MaxWorkers:4,PollInterval:time.Second}
 }
 runSide:=func(c context.Context,o LiveOptions)error{
  return runRelationalLive(c,o,opts,func(c context.Context)(*relationalDispatch,error){
   conn,x:=pgx.Connect(c,dsn);if x!=nil{return nil,x}
   fail:=func(x error)(*relationalDispatch,error){conn.Close(context.Background());return nil,x}
   if _,x=conn.Exec(c,"SET ROLE "+pgx.Identifier{o.Role}.Sanitize());x!=nil{return fail(x)}
   d:=&relationalDispatch{role:relationalStageRole(o.Side),opts:opts,slotRouting:true}
   switch o.Side{
   case "a":d.a,x=prepareRelationalAStage(c,conn);if x==nil{d.a.slotLabTarget=1000000}
   case "b":if _,x=conn.Exec(c,"SET default_transaction_read_only=on");x==nil{d.b,x=prepareRelationalBStage(c,conn)}
   case "c":d.c,x=prepareRelationalCStage(c,conn)
   }
   if x!=nil{return fail(x)};return d,nil
  })
 }
 for _,side:=range []string{"a","b","c"}{
  state:=t.TempDir();if e=os.Chmod(state,0700);e!=nil{t.Fatal(e)}
  states[side]=state
  o:=options(side,state)
  if side=="b"{o.Report=func(p LiveProgress){verified.Add(p.Records)}}
  go func(){results<-runSide(run,o)}()
 }
 // Prior disposable fixtures include legacy pending originals in
 // different custody roots. Exercise the production native-only
 // controller: it must never enter the legacy row deletion queue.
 go func(){
  o:=LiveOptions{Side:"reclaim",Sensor:sensor,Authorization:CloneWriteAuthorization,Relational:true,MinWorkers:1,MaxWorkers:4,PollInterval:time.Second}
  results<-runNativeSlotReclaim(run,o,opts,16,45*time.Second,func(c context.Context)(*relationalAReclaimer,error){
   conn,x:=pgx.Connect(c,dsn);if x!=nil{return nil,x}
   if _,x=conn.Exec(c,"SET ROLE pf_retained_reclaim");x!=nil{conn.Close(context.Background());return nil,x}
   a,x:=prepareRelationalAReclaimer(c,conn);if x!=nil{conn.Close(context.Background());return nil,x}
   return a,nil
  },nil)
 }()
 joined:=0
 defer func(){stop();for joined<4{<-results;joined++}}()
 began:=time.Now();last:=began;prior:=before;var priorB,peak int64
 ticker:=time.NewTicker(time.Second);defer ticker.Stop()
 for{
  select{
  case x:=<-results:joined++;t.Fatal("concurrent service exited before completion",x)
  case <-ctx.Done():t.Fatal("concurrent workload timeout",ctx.Err())
  case <-ticker.C:
   s,x:=measure();if x!=nil{t.Fatal(x)}
   b:=verified.Load()
   if s.bytes>peak{peak=s.bytes}
   if s.a>total||s.c>s.a||s.reclaimed>s.c||b>total{t.Fatal("concurrent conservation",s,b,total)}
   now:=time.Now();elapsed:=now.Sub(last).Seconds()
   if elapsed>=5||s.reclaimed==total{
    t.Logf("SLOT_SAMPLE seconds=%.2f a_records=%d b_reported=%d c_records=%d reclaimed=%d a_rate=%.0f b_rate=%.0f c_rate=%.0f reclaim_rate=%.0f slot_bytes=%d wal_bytes=%d active=%d open=%d sealed=%d free=%d",now.Sub(began).Seconds(),s.a,b,s.c,s.reclaimed,float64(s.a-prior.a)/elapsed,float64(b-priorB)/elapsed,float64(s.c-prior.c)/elapsed,float64(s.reclaimed-prior.reclaimed)/elapsed,s.bytes,s.wal,s.active,s.open,s.sealed,s.free)
    prior=s;priorB=b;last=now
   }
   if s.a==total&&s.c==total&&s.reclaimed==total&&b==total{
    stop()
    for joined<4{if x=<-results;x!=nil&&!errors.Is(x,context.Canceled){joined++;t.Fatal("shutdown",x)};joined++}
    if n,x:=store.ReapVerified(broot);x!=nil||n!=batches{t.Fatal("receiver retirement",n,x)}
    var legacy,expired,covered int64
    if x=admin.QueryRow(ctx,`SELECT
    (SELECT count(*) FROM pathfinder_a_stage.sensor_observation o JOIN pathfinder.sensor_batch b USING(batch_id) WHERE b.sensor_id=$1::uuid),
    (SELECT coalesce(sum(c.expired_records),0) FROM pathfinder_c_retained.batch_completion c JOIN pathfinder.sensor_batch b USING(batch_id) WHERE b.sensor_id=$1::uuid),
    (SELECT coalesce(sum(c.summarized_records+c.individual_records),0) FROM pathfinder_c_retained.batch_completion c JOIN pathfinder.sensor_batch b USING(batch_id) WHERE b.sensor_id=$1::uuid)`,sensor.SensorUUID).Scan(&legacy,&expired,&covered);x!=nil||legacy!=0||expired!=0||covered!=total{t.Fatal("terminal coverage",legacy,expired,covered,x)}
    drainElapsed:=time.Since(began).Seconds()
    // Restart B with its original database/role/roster state. Settled
    // custody must not yield additional completion or record counts.
    restart,finish:=context.WithTimeout(ctx,10*time.Second)
    bopts:=options("b",states["b"])
    reported:=false
    bopts.Report=func(p LiveProgress){
     if p.Side=="b"&&p.Completed==0&&p.Records==0&&p.Deferred==0{reported=true;finish()}
    }
    x=runSide(restart,bopts);finish()
    if x!=nil||!reported{t.Fatal("native B restart",reported,x)}
    // A state root is valid on disk, but belongs exclusively to A.
    // Changing its owner side must fail before any worker processes data.
    wrong,stopWrong:=context.WithTimeout(ctx,10*time.Second)
    bopts.StateDir=states["a"];bopts.Report=nil
    x=runSide(wrong,bopts);stopWrong()
    if x==nil||!strings.Contains(x.Error(),"checkpoint conflicts with custody"){t.Fatal("native B accepted A state binding",x)}
    t.Logf("SLOT_CONCURRENT_PASS records=%d seconds=%.2f end_to_end_rate=%.0f peak_sampled_slot_bytes=%d baseline_slot_bytes=%d wal_bytes=%d",total,drainElapsed,float64(total)/drainElapsed,peak,before.bytes,s.wal)
    return
   }
  }
 }
}
