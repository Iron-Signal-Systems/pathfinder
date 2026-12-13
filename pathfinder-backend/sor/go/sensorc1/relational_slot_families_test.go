package sensorc1

import (
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "errors"
 "os"
 "strings"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
 "github.com/jackc/pgx/v5"
)

func TestSlotLabSchemaAllowlist(t *testing.T){
 for _,s:=range []string{"pathfinder_slot_lab_1","pathfinder_slot_lab_32"}{if !validSlotLabSchema(s){t.Fatal(s)}}
 for _,s:=range []string{"pathfinder","pathfinder_a_stage","pathfinder_slot_lab_0","pathfinder_slot_lab_33","pathfinder_slot_lab_01","pathfinder_slot_lab_+1","pathfinder_slot_lab_1;DROP TABLE x"}{if validSlotLabSchema(s){t.Fatal(s)}}
}

// Reuse the exact seven-family mixed-age terminal fixtures, including
// nested child rows and wireless report counts. New original identities
// keep native coverage independent from the preceding legacy tests.
func exerciseNativeSlotFamily(t *testing.T,ctx context.Context,dsn string,admin *pgx.Conn,contract string,sensor LiveSensor,in terminalLifecycleInput){
 t.Helper()
 ac,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer ac.Close(context.Background())
 if _,e=ac.Exec(ctx,"SET ROLE pf_retained_a");e!=nil{t.Fatal(e)}
 if x:=checkNativeSlotEpoch(ctx,ac);x==nil||!strings.Contains(x.Error(),"refuses mixed/legacy"){t.Fatal("mixed epoch accepted",x)}
 a,e:=prepareRelationalAStage(ctx,ac);if e!=nil{t.Fatal(e)}
 a.slotLabTarget=1000000
 bc,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer bc.Close(context.Background())
 if _,e=bc.Exec(ctx,"SET ROLE pf_retained_b; SET default_transaction_read_only=on");e!=nil{t.Fatal(e)}
 b,e:=prepareRelationalBStage(ctx,bc);if e!=nil{t.Fatal(e)}
 cc,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer cc.Close(context.Background())
 if _,e=cc.Exec(ctx,"SET ROLE pf_retained_c");e!=nil{t.Fatal(e)}
 c,e:=prepareRelationalCStage(ctx,cc);if e!=nil{t.Fatal(e)}
 ready,broot,croot:=t.TempDir(),t.TempDir(),t.TempDir()
 for _,p:=range []string{ready,broot,croot}{if e=os.Chmod(p,0750);e!=nil{t.Fatal(e)}}
 store,e:=sensoringest.OpenReadyCustodyV7Wireless(ready);if e!=nil{t.Fatal(e)}
 if e=store.EnableCorrelationRetirementCandidate(sensoringest.CorrelationRetirementConfig{BRoot:broot,CRoot:croot,ContractSHA256:contract});e!=nil{t.Fatal(e)}
 payload:=append(append([]byte(nil),in.old...),in.current...)
 batch:=sensoringest.Batch{SensorID:sensor.SensorID,Stream:in.stream,SchemaVersion:in.version,BatchID:"native-slot-terminal-"+string(in.stream),Payload:payload}
 count:=bytes.Count(payload,[]byte{'\n'})
 if !in.reports&&in.stream!=sensoringest.Observations{
  if _,e=store.Preserve(batch);e!=nil{t.Fatal(e)}
 }else{
  sum:=sha256.Sum256(payload);h:=hex.EncodeToString(sum[:])
  desc:=bulk.Descriptor{SensorID:sensor.SensorID,Stream:string(in.stream),SchemaVersion:in.version,BatchID:batch.BatchID,PayloadSHA256:h,PayloadBytes:len(payload),RecordCount:count,Encoding:"identity",EncodedSHA256:h,EncodedBytes:len(payload)}
  p,x:=bulk.BuildPlan(bulk.Manifest{Members:[]bulk.Descriptor{desc}},bulk.MaxWireBytes);if x!=nil{t.Fatal(x)}
  if _,e=store.PreserveBulk(ctx,bytes.NewReader(payload),p);e!=nil{t.Fatal(e)}
 }
 key,e:=sensoringest.ReadyKey(sensor.SensorID,in.stream,batch.BatchID);if e!=nil{t.Fatal(e)}
 opts:=relationalDispatchOptions{ReadyRoot:ready,BRoot:broot,CRoot:croot,Contract:contract,MaxRecords:1,MaxBytes:liveProjectionSourceBytes,WirelessRecords:1}
 da:=relationalDispatch{role:relationalRoleA,opts:opts,a:a}
 // Exercise the actual live A worker's backpressure path. With every
 // empty slot temporarily disabled, reservation must roll back and
 // return deferred; the restricted manager activates one existing slot.
 if e=checkSlotRuntimeMode(ctx,ac,true);e!=nil{t.Fatal(e)}
 if e=checkSlotRuntimeMode(ctx,ac,false);e==nil{t.Fatal("legacy mode accepted installed slot schema")}
 if _,e=admin.Exec(ctx,"UPDATE pathfinder_slot_lab.slot SET enabled=false WHERE state='free'");e!=nil{t.Fatal(e)}
 defer func(){if _,x:=admin.Exec(ctx,"UPDATE pathfinder_slot_lab.slot SET enabled=true WHERE state='free'");x!=nil{t.Error(x)}}()
 receipt,e:=sensoringest.ReadReadyReceipt(ready,key);if e!=nil{t.Fatal(e)}
 worker:=relationalLiveWorker{dispatch:&da,options:LiveOptions{Side:"a",Sensor:sensor},conn:ac}
 if done,x:=worker.process(ctx,key,receipt);x!=nil||done{t.Fatal("native capacity deferral",done,x)}
 var enabled,registered int64
 if e=admin.QueryRow(ctx,"SELECT (SELECT count(*) FROM pathfinder_slot_lab.slot WHERE enabled),(SELECT count(*) FROM pathfinder.sensor_batch WHERE batch_id=$1::uuid)",sensorsor.ID("receiver-live-batch-v1",sensor.SensorUUID,string(in.stream),batch.BatchID)).Scan(&enabled,&registered);e!=nil||enabled!=1||registered!=0{t.Fatal("capacity activation or rollback",enabled,registered,e)}
 // The route must defer before A completion, not select legacy A.
 if _,x:=lookupSlotLab(ctx,bc,receipt,sensor);!errors.Is(x,errLiveOriginalNotCommitted){t.Fatal("uncommitted native assignment",x)}
 if p,x:=da.process(ctx,key,sensor);x!=nil||p.Records!=int64(count)||p.Replay{t.Fatal("native A",p,x)}
 // Simulate process loss after durable A commit and before its local
 // scheduling checkpoint: discard the connection and prepared worker.
 if e=ac.Close(ctx);e!=nil{t.Fatal(e)}
 ac,e=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer ac.Close(context.Background())
 if _,e=ac.Exec(ctx,"SET ROLE pf_retained_a");e!=nil{t.Fatal(e)}
 a,e=prepareRelationalAStage(ctx,ac);if e!=nil{t.Fatal(e)}
 a.slotLabTarget=1000000;da.a=a
 if p,x:=da.process(ctx,key,sensor);x!=nil||!p.Replay{t.Fatal("native A restart replay",p,x)}
 id:=sensorsor.ID("receiver-live-batch-v1",sensor.SensorUUID,string(in.stream),batch.BatchID)
 var slot int;var gen int64;var legacy int64
 if e=admin.QueryRow(ctx,"SELECT slot_id,generation,(SELECT count(*) FROM pathfinder_a_stage."+in.aParent+" WHERE batch_id=$1::uuid) FROM pathfinder_slot_lab.member WHERE batch_id=$1::uuid",id).Scan(&slot,&gen,&legacy);e!=nil||legacy!=0{t.Fatal("slot assignment",slot,gen,legacy,e)}
 verify:=func(g int64)(sensoringest.ReadyReceipt,error){
  switch in.stream{
  case "wifi":return verifyRelationalBWirelessInSlot[w.WiFiFacts](ctx,b,ready,key,sensor,1,slot,g)
  case "bluetooth_classic":return verifyRelationalBWirelessInSlot[w.ClassicFacts](ctx,b,ready,key,sensor,1,slot,g)
  case "bluetooth_le":return verifyRelationalBWirelessInSlot[w.LEFacts](ctx,b,ready,key,sensor,1,slot,g)
  default:return b.verifyInSlot(ctx,ready,key,sensor,1,liveProjectionSourceBytes,slot,g)
  }
 }
 if _,e=verify(gen+1);e==nil{t.Fatal("stale B generation")}
 db:=relationalDispatch{role:relationalRoleB,opts:opts,b:b,slotRouting:true}
 if p,x:=db.process(ctx,key,sensor);x!=nil||p.Records!=int64(count){t.Fatal("native B dispatch",p,x)}
 meta,e:=sensoringest.ReadReadyReceipt(ready,key);if e!=nil{t.Fatal(e)}
 if _,e=c.commitInSlot(ctx,ready,broot,key,sensor,slot,gen+1);e==nil{t.Fatal("stale C generation")}
 // Commit C without publishing to exercise the actual deferred page.
 rc,x:=pgx.Connect(ctx,dsn);if x!=nil{t.Fatal(x)};defer rc.Close(context.Background())
 if _,x=rc.Exec(ctx,"SET ROLE pf_retained_reclaim");x!=nil{t.Fatal(x)}
 if p,x:=c.commitInSlot(ctx,ready,broot,key,sensor,slot,gen);x!=nil||p.Summarized+p.Individual+p.Expired!=int64(count){t.Fatal("native C commit",p,x)}
 nativeCursor:=slotLabReclaimCursor{}
 ro:=LiveOptions{Side:"reclaim",Sensor:sensor}
 if p,x:=reclaimSlotLabPage(ctx,rc,ro,opts,&nativeCursor,1);x!=nil||p.Deferred!=1||p.Authorized!=0||p.Slots!=0||nativeCursor.Batch!=id{t.Fatal("native unpublished proof deferral",p,nativeCursor,x)}
 if p,x:=reclaimSlotLabPage(ctx,rc,ro,opts,&nativeCursor,1);x!=nil||p.Examined!=0||!nativeCursor.At.IsZero(){t.Fatal("native cursor sweep reset",p,nativeCursor,x)}
 // No C process or connection survives the committed but unpublished
 // boundary. Recovery must publish from the same durable SQL coverage.
 if e=cc.Close(ctx);e!=nil{t.Fatal(e)}
 cc,e=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer cc.Close(context.Background())
 if _,e=cc.Exec(ctx,"SET ROLE pf_retained_c");e!=nil{t.Fatal(e)}
 c,e=prepareRelationalCStage(ctx,cc);if e!=nil{t.Fatal(e)}
 dc:=relationalDispatch{role:relationalRoleC,opts:opts,c:c,slotRouting:true}
 if p,x:=dc.process(ctx,key,sensor);x!=nil||p.Records!=int64(count)||!p.Replay{t.Fatal("native C publication recovery",p,x)}
 if p,x:=dc.process(ctx,key,sensor);x!=nil||!p.Replay{t.Fatal("native C replay",p,x)}
 // Native pending work must not enter the adaptive legacy row queue.
 legacyReclaim,x:=prepareRelationalAReclaimer(ctx,rc);if x!=nil{t.Fatal(x)}
 cursor:=relationalReclaimCursor{}
 for{
  page,x:=legacyReclaim.reclaimPage(ctx,&cursor,128);if x!=nil{t.Fatal(x)}
  for _,item:=range page{if item.batch==id{t.Fatal("native original in legacy row queue")}}
  if len(page)<128{break};last:=page[len(page)-1];cursor=relationalReclaimCursor{At:last.at,Batch:last.batch}
 }
 if _,x=legacyReclaim.reclaim(ctx,ready,broot,croot,key,contract,sensor);x==nil||x.Error()!="slot-owned original requires slot reclamation"{t.Fatal("legacy reclaimer did not refuse native batch",x)}
 proof,e:=sensoringest.ReadCorrelationCompletion(croot,key,meta,contract);if e!=nil{t.Fatal(e)}
 expected:=sensoringest.CorrelationDisposition{ExpiredRecords:int64(bytes.Count(in.old,[]byte{'\n'}))}
 if in.individual{expected.IndividualRecords=1}else if in.reports{expected.SummarizedRecords=1;expected.SourceReports=140;expected.RetainedReports=40;expected.ExpiredReports=100}else{expected.IndividualRecords=1;expected.SummarizedRecords=1}
 if proof.CorrelationDisposition!=expected{t.Fatal("native conservation",proof.CorrelationDisposition,expected)}
 // Age-based sealing is performed by the restricted service manager,
 // not an administrative seal call. Only the fixture adjusts the clock.
 if _,e=admin.Exec(ctx,"UPDATE pathfinder_slot_lab.slot SET opened_at=clock_timestamp()-interval '31 seconds' WHERE id=$1 AND generation=$2",slot,gen);e!=nil{t.Fatal(e)}
 if e=manageNativeSlots(ctx,rc,0,0);e!=nil{t.Fatal(e)}
 var state string
 if e=admin.QueryRow(ctx,"SELECT state FROM pathfinder_slot_lab.slot WHERE id=$1",slot).Scan(&state);e!=nil||state!="sealed"{t.Fatal("runtime age sealing",state,e)}
 if n,e:=store.ReapVerified(broot);e!=nil||n!=1{t.Fatal("native receiver retirement",n,e)}
 // Persist the exact authorization, then lose the controller and
 // its in-memory cursor before it can release the sealed generation.
 auth,e:=rc.Begin(ctx);if e!=nil{t.Fatal(e)}
 if e=authorizeSlotLab(ctx,auth,opts,key,sensor,slot,gen);e!=nil{_ = auth.Rollback(ctx);t.Fatal(e)}
 if e=auth.Commit(ctx);e!=nil{t.Fatal(e)}
 // Interrupt a real release transaction before commit. Closing its
 // session must roll back both ledgers, the TRUNCATE and generation.
 interrupted,e:=rc.Begin(ctx);if e!=nil{t.Fatal(e)}
 var removed int64
 if e=interrupted.QueryRow(ctx,"SELECT pathfinder_slot_lab.reclaim($1,$2)",slot,gen).Scan(&removed);e!=nil||removed!=int64(count){_ = interrupted.Rollback(ctx);t.Fatal("interrupted release",removed,e)}
 if e=rc.Close(ctx);e!=nil{t.Fatal(e)}
 rc,e=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer rc.Close(context.Background())
 if _,e=rc.Exec(ctx,"SET ROLE pf_retained_reclaim");e!=nil{t.Fatal(e)}
 var intact bool
 if e=admin.QueryRow(ctx,`SELECT m.authorized_at IS NOT NULL AND m.reclaimed_at IS NULL
 AND a.reclaimed_at IS NULL AND s.generation=m.generation AND s.state='sealed'
 FROM pathfinder_slot_lab.member m JOIN pathfinder_a_stage.batch_completion a USING(batch_id)
 JOIN pathfinder_slot_lab.slot s ON s.id=m.slot_id WHERE m.batch_id=$1::uuid`,id).Scan(&intact);e!=nil||!intact{t.Fatal("interrupted release checkpoint",intact,e)}
 schemaBefore,e:=slotLabSchema(slot,gen);if e!=nil{t.Fatal(e)}
 var restored int64
 if e=admin.QueryRow(ctx,"SELECT count(*) FROM "+schemaBefore+"."+in.aParent).Scan(&restored);e!=nil||restored!=int64(count){t.Fatal("interrupted release lost rows",restored,e)}
 // A reader's generation lease must defer release without blocking
 // the controller. The authorized ledger and typed rows remain intact.
 lease,e:=admin.Begin(ctx);if e!=nil{t.Fatal(e)}
 defer lease.Rollback(context.Background())
 if _,e=lease.Exec(ctx,"SELECT pg_advisory_xact_lock_shared(731942,$1)",slot);e!=nil{t.Fatal(e)}
 blockedCtx,blockedCancel:=context.WithTimeout(ctx,time.Second)
 n,released,x:=tryReleaseNativeSlot(blockedCtx,rc,slot,gen)
 blockedCancel()
 if x!=nil||released||n!=0{t.Fatal("busy slot must defer",n,released,x)}
 if e=lease.Rollback(ctx);e!=nil{t.Fatal(e)}
 nativeCursor=slotLabReclaimCursor{}
 progress,e:=reclaimSlotLabPage(ctx,rc,ro,opts,&nativeCursor,128)
 if e!=nil||progress.Authorized!=0||progress.Slots!=1||progress.Records!=int64(count){t.Fatal("native reclaim restart",progress,e)}
 // An uncertain successful commit must be recognized by the next
 // sweep. The old generation cannot release the now-free slot again.
 progress,e=reclaimSlotLabPage(ctx,rc,ro,opts,&nativeCursor,128)
 if e!=nil||progress.Authorized!=0||progress.Slots!=0||progress.Records!=0{t.Fatal("native reclaim restart replay",progress,e)}
 if _,e=rc.Exec(ctx,"SELECT pathfinder_slot_lab.reclaim($1,$2)",slot,gen);e==nil{t.Fatal("released generation accepted again")}
 // Verify the real runtime roles have no direct release or ledger writes.
 for _,role:=range []string{"pf_retained_a","pf_retained_b","pf_retained_c","pf_retained_reclaim"}{
  var denied bool
  if e=admin.QueryRow(ctx,`SELECT NOT has_table_privilege($1,'pathfinder_slot_lab.member','INSERT,UPDATE,DELETE,TRUNCATE')
   AND NOT has_table_privilege($1,'pathfinder_slot_lab_1.sensor_observation','DELETE,TRUNCATE')
   AND NOT has_schema_privilege($1,'pathfinder_slot_lab_1','CREATE')
   AND NOT has_function_privilege($1,'pathfinder_slot_lab.provision(integer)','EXECUTE')
   AND NOT has_function_privilege($1,'pathfinder_slot_lab.manage(integer,bigint,bigint,interval,bigint,bigint)','EXECUTE')
   AND (has_function_privilege($1,'pathfinder_slot_lab.reclaim(integer,bigint)','EXECUTE')=($1='pf_retained_reclaim'))
   AND (has_function_privilege($1,'pathfinder_slot_lab.reserve_native(uuid,text,bigint)','EXECUTE')=($1='pf_retained_a'))
   AND (has_function_privilege($1,'pathfinder_slot_lab.manage_native(bigint,bigint)','EXECUTE')=($1 IN ('pf_retained_a','pf_retained_reclaim')))`,role).Scan(&denied);e!=nil||!denied{t.Fatal("slot role boundary",role,denied,e)}
 }
 var pinSettled bool
 if e=admin.QueryRow(ctx,"SELECT a.reclaimed_at IS NOT NULL AND a.reclaimed_at=m.reclaimed_at FROM pathfinder_a_stage.batch_completion a JOIN pathfinder_slot_lab.member m USING(batch_id) WHERE a.batch_id=$1::uuid",id).Scan(&pinSettled);e!=nil||!pinSettled{t.Fatal("native shared checkpoint",pinSettled,e)}
 // Existing independent owner proof GC must now recognize the exact
 // terminal pin, without requiring the other owner's file.
 for _,side:=range []string{"b","c"}{
  gcConn,x:=pgx.Connect(ctx,dsn);if x!=nil{t.Fatal(x)}
  if _,x=gcConn.Exec(ctx,"SET ROLE "+pgx.Identifier{"pf_retained_"+side}.Sanitize());x!=nil{gcConn.Close(ctx);t.Fatal(x)}
  cursor:=relationalProofGC{}
  p,x:=cursor.pass(ctx,gcConn,LiveOptions{Side:side,Sensor:sensor},opts,1)
  cursor.close();gcConn.Close(ctx)
  if x!=nil||p.Removed!=1{t.Fatal("native proof GC",side,p,x)}
 }
 schema,e:=slotLabSchema(slot,gen);if e!=nil{t.Fatal(e)}
 var remaining int64;var next int64
 if e=admin.QueryRow(ctx,"SELECT (SELECT count(*) FROM "+schema+"."+in.aParent+"),generation FROM pathfinder_slot_lab.slot WHERE id=$1",slot).Scan(&remaining,&next);e!=nil||remaining!=0||next!=gen+1{t.Fatal("native reuse",remaining,next,e)}
}
