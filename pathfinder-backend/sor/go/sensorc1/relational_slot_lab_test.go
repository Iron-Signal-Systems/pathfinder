package sensorc1

import (
 "context"
 "errors"
 "strings"
 "os"
 "time"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 "testing"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "github.com/jackc/pgx/v5"
 "github.com/jackc/pgx/v5/pgconn"
)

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
 // Independent B must not accept custody before A has durably committed.
 if _,e=b.verify(ctx,ready,key,sensor,2,liveProjectionSourceBytes);e!=errLiveOriginalNotCommitted{t.Fatal("B accepted uncommitted original or returned unexpected error",e)}
 pending,e:=sensoringest.ReadReadyReceipt(ready,key);if e!=nil{t.Fatal(e)}
 if _,e=lookupSlotLab(ctx,bc,pending,sensor);e!=errLiveOriginalNotCommitted{t.Fatal("native B lookup admitted uncommitted original",e)}
 if p,x:=a.commit(ctx,ready,key,sensor,2,liveProjectionSourceBytes);x!=nil||p.NewRecords!=3{t.Fatal("native A",p,x)}
 if p,x:=a.commit(ctx,ready,key,sensor,2,liveProjectionSourceBytes);x!=nil||p.ReplayedRecords!=3{t.Fatal("native A replay",p,x)}
 var slot int;var gen int64;var legacy int
 if e=admin.QueryRow(ctx,"SELECT slot_id,generation,(SELECT count(*) FROM pathfinder_a_stage.sensor_observation WHERE batch_id=$1::uuid) FROM pathfinder_slot_lab.member WHERE batch_id=$1::uuid",id).Scan(&slot,&gen,&legacy);e!=nil||legacy!=0{t.Fatal("A routing",slot,gen,legacy,e)}
 if _,e=b.verifyInSlot(ctx,ready,key,sensor,2,liveProjectionSourceBytes,slot,gen+1);e==nil{t.Fatal("B accepted stale generation")}
 // The disposable administrator deliberately tampers with registered
 // custody metadata. B must reject even though all slot rows match.
 meta,e:=sensoringest.ReadReadyReceipt(ready,key);if e!=nil{t.Fatal(e)}
 if _,e=admin.Exec(ctx,"UPDATE pathfinder.sensor_batch SET preserved_at=preserved_at+interval '1 second' WHERE batch_id=$1::uuid",id);e!=nil{t.Fatal(e)}
 if _,e=b.verifyInSlot(ctx,ready,key,sensor,2,liveProjectionSourceBytes,slot,gen);e==nil{t.Fatal("native B accepted changed receiver timestamp")}
 if _,e=admin.Exec(ctx,"UPDATE pathfinder.sensor_batch SET preserved_at=$2 WHERE batch_id=$1::uuid",id,localPGTime(meta.PreservedAt));e!=nil{t.Fatal(e)}
 // Native slots use a non-partitioned original-ordinal uniqueness
 // fence. A different timestamp must not hide a duplicated ordinal.
 schema,e:=slotLabSchema(slot,gen);if e!=nil{t.Fatal(e)}
 parent:=schema+".sensor_observation"
 columns:=sensorsor.RelationalSchema["sensor_observation"]
 values:=append([]string(nil),columns...)
 for i,col:=range columns{
  switch col{
  case "observed_at":values[i]="observed_at+interval '1 day'"
  case "observed_at_ns":values[i]="observed_at_ns+86400000000000"
  }
 }
 _,e=admin.Exec(ctx,"INSERT INTO "+parent+" ("+strings.Join(columns,",")+") SELECT "+strings.Join(values,",")+" FROM "+parent+" WHERE batch_id=$1::uuid AND record_ordinal=1",id)
 var duplicate *pgconn.PgError
 if !errors.As(e,&duplicate)||duplicate.Code!="23505"{t.Fatal("native ordinal duplicate across timestamps was not rejected by uniqueness",e)}
 // Count and byte-correct metadata are not proof of an exact source ordinal.
 if _,e=admin.Exec(ctx,"UPDATE "+parent+" SET segment_record_ordinal=segment_record_ordinal+100 WHERE batch_id=$1::uuid AND record_ordinal=1",id);e!=nil{t.Fatal(e)}
 if _,e=b.verifyInSlot(ctx,ready,key,sensor,2,liveProjectionSourceBytes,slot,gen);e==nil{t.Fatal("native B accepted changed source ordinal")}
 if _,e=admin.Exec(ctx,"UPDATE "+parent+" SET segment_record_ordinal=segment_record_ordinal-100 WHERE batch_id=$1::uuid AND record_ordinal=1",id);e!=nil{t.Fatal(e)}
 // Delete one exact DNS child in the disposable slot, then restore its
 // original typed values. The independent B proof must reject the omission.
 child:=schema+".sensor_dns_question"
 var childAt time.Time
 var childID,childName,childType string
 var childOrdinal int32
 if e=admin.QueryRow(ctx,"DELETE FROM "+child+" q USING "+parent+" o WHERE q.observation_id=o.observation_id AND q.observation_at=o.observed_at AND o.batch_id=$1::uuid RETURNING q.observation_at,q.observation_id::text,q.question_ordinal,q.question_name,q.question_type",id).Scan(&childAt,&childID,&childOrdinal,&childName,&childType);e!=nil{t.Fatal(e)}
 if _,e=b.verifyInSlot(ctx,ready,key,sensor,2,liveProjectionSourceBytes,slot,gen);e==nil{t.Fatal("native B accepted missing DNS child")}
 if _,e=admin.Exec(ctx,"INSERT INTO "+child+" (observation_at,observation_id,question_ordinal,question_name,question_type) VALUES($1,$2::text::uuid,$3,$4,$5)",childAt,childID,childOrdinal,childName,childType);e!=nil{t.Fatal(e)}
 // A child with the correct ordinal but modified typed content, or an
 // unexpected trailing child, must also fail the independent comparator.
 if _,e=admin.Exec(ctx,"UPDATE "+child+" SET question_name='changed.invalid' WHERE observation_id=$1::uuid AND observation_at=$2 AND question_ordinal=$3",childID,childAt,childOrdinal);e!=nil{t.Fatal(e)}
 if _,e=b.verifyInSlot(ctx,ready,key,sensor,2,liveProjectionSourceBytes,slot,gen);e==nil{t.Fatal("native B accepted changed child")}
 if _,e=admin.Exec(ctx,"UPDATE "+child+" SET question_name=$4 WHERE observation_id=$1::uuid AND observation_at=$2 AND question_ordinal=$3",childID,childAt,childOrdinal,childName);e!=nil{t.Fatal(e)}
 if _,e=admin.Exec(ctx,"INSERT INTO "+child+" (observation_at,observation_id,question_ordinal,question_name,question_type) VALUES($1,$2::text::uuid,99,'extra.invalid','A')",childAt,childID);e!=nil{t.Fatal(e)}
 if _,e=b.verifyInSlot(ctx,ready,key,sensor,2,liveProjectionSourceBytes,slot,gen);e==nil{t.Fatal("native B accepted unexpected child")}
 if _,e=admin.Exec(ctx,"DELETE FROM "+child+" WHERE observation_id=$1::uuid AND observation_at=$2 AND question_ordinal=99",childID,childAt);e!=nil{t.Fatal(e)}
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
 if e=admin.QueryRow(ctx,"SELECT (SELECT source_records FROM pathfinder_c_retained.batch_completion WHERE batch_id=$1::uuid),(SELECT count(*) FROM "+schema+".sensor_observation)",id).Scan(&retained,&remaining);e!=nil||retained!=3||remaining!=0{t.Fatal("native conservation",retained,remaining,e)}
}
