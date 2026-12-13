package sensorc1

import (
 "context"
 "errors"
 "os"
 "time"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 "strings"
 "testing"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "github.com/jackc/pgx/v5"
)

// Lab bridge only. Authorization uses the same exact receiver receipt,
// independent B proof, C publication and committed SQL conservation as
// the deployed reclaimer. No runtime grants or slot routing exist yet.
// The caller must hold the original and slot generation through commit.
func authorizeSlotLab(ctx context.Context,tx pgx.Tx,opts relationalDispatchOptions,key string,sensor LiveSensor,slot int,generation int64)error{
 if e:=sensoringest.CheckCorrelationPublicationRoots(opts.ReadyRoot,opts.BRoot,opts.CRoot,opts.Contract);e!=nil{return e}
 meta,e:=readReclaimReceipt(opts.ReadyRoot,key);if e!=nil{return e}
 if meta.SensorID!=sensor.SensorID||!safeID.MatchString(sensor.SensorID)||!uuidPattern.MatchString(sensor.SensorUUID){return errors.New("slot receipt identity mismatch")}
 b,e:=sensoringest.ReadCorrelationVerificationProof(opts.BRoot,key,meta);if e!=nil{return e}
 c,e:=sensoringest.ReadCorrelationCompletion(opts.CRoot,key,meta,opts.Contract);if e!=nil{return e}
 pin:=strings.TrimSuffix(string(b),"\n")
 id:=sensorsor.ID("receiver-live-batch-v1",sensor.SensorUUID,string(meta.Stream),meta.BatchID)
 if e=lockBulkOriginals(ctx,tx,[]sensorsor.BatchSQL{{SensorUUID:sensor.SensorUUID,Stream:string(meta.Stream),WireBatchID:meta.BatchID,BatchUUID:id}});e!=nil{return e}
 d,e:=readCommittedDisposition(ctx,tx,meta,key,opts.Contract,sensor,pin,id);if e!=nil{return e}
 if d!=c.CorrelationDisposition{return errors.New("slot C proof differs from durable SQL")}
 _,e=tx.Exec(ctx,"SELECT pathfinder_slot_lab.authorize($1::uuid,$2,$3,$4)",id,slot,generation,pin)
 return e
}

// The existing acceptance test runs the real A/B/C lifecycle. Mirror
// its exact typed observation and DNS children into a lab slot solely
// to test the release boundary. This does NOT verify slot-native A/B/C.
func exerciseSlotLab(t *testing.T,ctx context.Context,conn *pgx.Conn,opts relationalDispatchOptions,key string,sensor LiveSensor,batchID string,expectPublished bool){
 t.Helper()
 tx,e:=conn.Begin(ctx);if e!=nil{t.Fatal(e)};defer tx.Rollback(context.Background())
 id:=sensorsor.ID("receiver-live-batch-v1",sensor.SensorUUID,"observations",batchID)
 var pin string
 if e=tx.QueryRow(ctx,"SELECT receipt_proof FROM pathfinder_a_stage.batch_completion WHERE batch_id=$1::uuid",id).Scan(&pin);e!=nil{t.Fatal(e)}
 var slot int;var gen int64
 if e=tx.QueryRow(ctx,"SELECT slot_id,generation FROM pathfinder_slot_lab.reserve($1::uuid,$2,1000000)",id,pin).Scan(&slot,&gen);e!=nil{t.Fatal(e)}
 // This fixture uses the first free slot; fixed identifiers prevent
 // evidence-controlled SQL. The lab transaction rolls back each trial.
 if slot!=1||gen!=1{t.Fatal("unexpected fixture slot",slot,gen)}
 if _,e=tx.Exec(ctx,"INSERT INTO pathfinder_slot_lab_1.sensor_observation SELECT * FROM pathfinder_a_stage.sensor_observation WHERE batch_id=$1::uuid",id);e!=nil{t.Fatal(e)}
 if _,e=tx.Exec(ctx,"INSERT INTO pathfinder_slot_lab_1.sensor_dns_question SELECT q.* FROM pathfinder_a_stage.sensor_dns_question q JOIN pathfinder_a_stage.sensor_observation o ON o.observation_id=q.observation_id AND o.observed_at=q.observation_at WHERE o.batch_id=$1::uuid",id);e!=nil{t.Fatal(e)}
 if _,e=tx.Exec(ctx,"SELECT pathfinder_slot_lab.seal($1,$2)",slot,gen);e!=nil{t.Fatal(e)}
 e=authorizeSlotLab(ctx,tx,opts,key,sensor,slot,gen)
 if !expectPublished{
  if e==nil{t.Fatal("unpublished C authorized slot")}
  var authorized bool
  if x:=tx.QueryRow(ctx,"SELECT authorized_at IS NOT NULL FROM pathfinder_slot_lab.member WHERE batch_id=$1::uuid",id).Scan(&authorized);x!=nil||authorized{t.Fatal("unpublished slot ledger",authorized,x)}
  return
 }
 if e!=nil{t.Fatal("real B/C slot authorization",e)}
 var removed int64
 if e=tx.QueryRow(ctx,"SELECT pathfinder_slot_lab.reclaim($1,$2)",slot,gen).Scan(&removed);e!=nil||removed!=4{t.Fatal("slot release",removed,e)}
 var left,legacy,retained int64
 var legacyReclaimed bool
 if e=tx.QueryRow(ctx,"SELECT reclaimed_at IS NOT NULL FROM pathfinder_a_stage.batch_completion WHERE batch_id=$1::uuid",id).Scan(&legacyReclaimed);e!=nil||legacyReclaimed{t.Fatal("mirror incorrectly retired shared A",legacyReclaimed,e)}
 if e=tx.QueryRow(ctx,"SELECT (SELECT count(*) FROM pathfinder_slot_lab_1.sensor_observation),(SELECT count(*) FROM pathfinder_a_stage.sensor_observation WHERE batch_id=$1::uuid),(SELECT source_records FROM pathfinder_c_retained.batch_completion WHERE batch_id=$1::uuid)",id).Scan(&left,&legacy,&retained);e!=nil||left!=0||legacy!=4||retained!=4{t.Fatal("slot release conservation",left,legacy,retained,e)}
}

// Native V7 lab path: original READY -> binary COPY directly to slot ->
// independent B readback from slot -> C reads slot -> proof-gated release.
// No mirror into the shared A evidence tables.
func TestRelationalSlotNativeV7Postgres(t *testing.T){
 dsn:=os.Getenv("PF_A_STAGE_DSN");if dsn==""||os.Getenv("PF_A_SLOT_LAB")!="1"{t.Skip("disposable slot fixture required")}
 ctx,cancel:=context.WithTimeout(context.Background(),120*time.Second);defer cancel()
 admin,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer admin.Close(context.Background())
 sensor:=LiveSensor{SensorID:sensorID,SensorUUID:sensorUUID}
 day:=time.Date(2026,12,12,0,0,0,0,time.UTC)
 provisionObservationFixture(t,ctx,admin,day)
 a,e:=prepareRelationalAStage(ctx,admin);if e!=nil{t.Fatal(e)}
 a.slotLabTarget=1000000
 bc,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer bc.Close(context.Background())
 if _,e=bc.Exec(ctx,"SET ROLE pf_retained_b; SET default_transaction_read_only=on");e!=nil{t.Fatal(e)}
 b,e:=prepareRelationalBStage(ctx,bc);if e!=nil{t.Fatal(e)}
 c,e:=prepareRelationalCStage(ctx,admin);if e!=nil{t.Fatal(e)}
 ready,broot,croot:=t.TempDir(),t.TempDir(),t.TempDir()
 for _,p:=range []string{ready,broot,croot}{if e=os.Chmod(p,0750);e!=nil{t.Fatal(e)}}
 custody,e:=sensoringest.OpenReadyCustodyV7(ready);if e!=nil{t.Fatal(e)}
 var contract string
 if e=admin.QueryRow(ctx,"SELECT pathfinder_c_retained.retained_contract()").Scan(&contract);e!=nil{t.Fatal(e)}
 if e=custody.EnableCorrelationRetirementCandidate(sensoringest.CorrelationRetirementConfig{BRoot:broot,CRoot:croot,ContractSHA256:contract});e!=nil{t.Fatal(e)}
 o:=v5.New();o.SensorID=sensor.SensorID;o.Observed.Network.Protocol="udp";o.Observed.Network.Family="ipv4";o.Observed.Network.SourceIP="192.0.2.41";o.Observed.Network.DestinationIP="192.0.2.42";o.Observed.Transport.SourcePort=32123;o.Observed.Transport.DestinationPort=32124
 var payload []byte
 for i:=0;i<3;i++{
  o.ObservedAt=day.Add(time.Duration(i)*time.Second)
  if i==2{o.Observed.DNS.Questions=[]v5.DNSQuestion{{Name:"slot-native.invalid",Type:"A"}}}
  raw,x:=retainedFixtureV7(o);if x!=nil{t.Fatal(x)};payload=append(payload,raw...);payload=append(payload,'\n')
 }
 batch:=sensoringest.Batch{SensorID:sensor.SensorID,Stream:sensoringest.Observations,SchemaVersion:"7",BatchID:"slot-native-v7-ci",Payload:payload}
 if _,e=preserveRetainedObservationFixture(ctx,custody,batch);e!=nil{t.Fatal(e)}
 key,e:=sensoringest.ReadyKey(sensor.SensorID,batch.Stream,batch.BatchID);if e!=nil{t.Fatal(e)}
 id:=sensorsor.ID("receiver-live-batch-v1",sensor.SensorUUID,string(batch.Stream),batch.BatchID)
 if p,x:=a.commit(ctx,ready,key,sensor,2,liveProjectionSourceBytes);x!=nil||p.NewRecords!=3{t.Fatal("native A",p,x)}
 if p,x:=a.commit(ctx,ready,key,sensor,2,liveProjectionSourceBytes);x!=nil||p.ReplayedRecords!=3{t.Fatal("native A replay",p,x)}
 var slot int;var gen int64;var legacy int
 if e=admin.QueryRow(ctx,"SELECT slot_id,generation,(SELECT count(*) FROM pathfinder_a_stage.sensor_observation WHERE batch_id=$1::uuid) FROM pathfinder_slot_lab.member WHERE batch_id=$1::uuid",id).Scan(&slot,&gen,&legacy);e!=nil||legacy!=0{t.Fatal("A routing",slot,gen,legacy,e)}
 if _,e=b.verifyInSlot(ctx,ready,key,sensor,2,liveProjectionSourceBytes,slot,gen+1);e==nil{t.Fatal("B accepted stale generation")}
 r,e:=b.verifyInSlot(ctx,ready,key,sensor,2,liveProjectionSourceBytes,slot,gen);if e!=nil{t.Fatal("native B",e)}
 if e=publishStageB(ctx,ready,broot,key,r);e!=nil{t.Fatal(e)}
 if _,e=c.commitInSlot(ctx,ready,broot,key,sensor,slot,gen+1);e==nil{t.Fatal("C accepted stale generation")}
 result,e:=c.commitInSlot(ctx,ready,broot,key,sensor,slot,gen);if e!=nil||result.Summarized!=2||result.Individual!=1{t.Fatal("native C",result,e)}
 if e=c.publishCommitted(ctx,ready,broot,croot,key,contract,sensor);e!=nil{t.Fatal(e)}
 if _,e=admin.Exec(ctx,"SELECT pathfinder_slot_lab.seal($1,$2)",slot,gen);e!=nil{t.Fatal(e)}
 if n,e:=custody.ReapVerified(broot);e!=nil||n!=1{t.Fatal("receiver retirement",n,e)}
 tx,e:=admin.Begin(ctx);if e!=nil{t.Fatal(e)};defer tx.Rollback(context.Background())
 opts:=relationalDispatchOptions{ReadyRoot:ready,BRoot:broot,CRoot:croot,Contract:contract}
 if e=authorizeSlotLab(ctx,tx,opts,key,sensor,slot,gen);e!=nil{t.Fatal(e)}
 var removed int64
 if e=tx.QueryRow(ctx,"SELECT pathfinder_slot_lab.reclaim($1,$2)",slot,gen).Scan(&removed);e!=nil||removed!=3{t.Fatal("native release",removed,e)}
 if e=tx.Commit(ctx);e!=nil{t.Fatal(e)}
 var retained,remaining int64
 schema,e:=slotLabSchema(slot,gen);if e!=nil{t.Fatal(e)}
 if e=admin.QueryRow(ctx,"SELECT (SELECT source_records FROM pathfinder_c_retained.batch_completion WHERE batch_id=$1::uuid),(SELECT count(*) FROM "+schema+".sensor_observation)",id).Scan(&retained,&remaining);e!=nil||retained!=3||remaining!=0{t.Fatal("native conservation",retained,remaining,e)}
}
