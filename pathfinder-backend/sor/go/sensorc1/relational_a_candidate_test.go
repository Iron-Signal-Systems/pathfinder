package sensorc1

import (
 "context"
 "bytes"
 "crypto/sha256"
 "encoding/hex"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
 "os"
 "path/filepath"
 "testing"
 "time"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
 v7 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv7"
 "github.com/jackc/pgx/v5"
)

func TestRelationalAStagePostgres(t *testing.T){
 dsn:=os.Getenv("PF_A_STAGE_DSN");if dsn==""{t.Skip("disposable fixture required")}
 ctx:=context.Background()
 conn,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer conn.Close(ctx)
 if _,e=conn.Exec(ctx,"INSERT INTO pathfinder.sensor(sensor_id,sensor_key,sensor_type,display_name) VALUES($1::text::uuid,$2,'fixture','A stage')",sensorUUID,sensorID);e!=nil{t.Fatal(e)}
 a,e:=prepareRelationalAStage(ctx,conn);if e!=nil{t.Fatal(e)}
 dir:=filepath.Join(t.TempDir(),"ready");if e=os.Mkdir(dir,0750);e!=nil{t.Fatal(e)}
 custody,e:=sensoringest.OpenReadyCustodyV7(dir);if e!=nil{t.Fatal(e)}
 o:=v5.New();o.SensorID=sensorID;o.Observed.Network.Protocol="tcp"
 var payload []byte
 for i:=0;i<5;i++{o.ObservedAt=time.Unix(1796390400+int64(i),123).UTC();o.Observed.DNS.Questions=[]v5.DNSQuestion{{Name:"example.org",Type:"A"}};raw,x:=retainedFixtureV7(o);if x!=nil{t.Fatal(x)};payload=append(payload,raw...);payload=append(payload,'\n')}
 batch:=sensoringest.Batch{SensorID:sensorID,Stream:sensoringest.Observations,SchemaVersion:"7",BatchID:"a-stage-go",Payload:payload}
 if _,e=preserveRetainedObservationFixture(ctx,custody,batch);e!=nil{t.Fatal(e)}
 key,e:=sensoringest.ReadyKey(sensorID,batch.Stream,batch.BatchID);if e!=nil{t.Fatal(e)}
 sensor:=LiveSensor{SensorID:sensorID,SensorUUID:sensorUUID}
 result,e:=a.commitDirectFixture(ctx,dir,key,sensor,2,liveProjectionSourceBytes);if e!=nil||result.NewRecords!=5||result.ProjectionWindows!=3{t.Fatal(result,e)}
 result,e=a.commitDirectFixture(ctx,dir,key,sensor,2,liveProjectionSourceBytes);if e!=nil||result.ReplayedRecords!=5||result.CopyCalls!=0{t.Fatal(result,e)}
 var rows,children,legacy,done int
 if e=conn.QueryRow(ctx,"SELECT (SELECT count(*) FROM pathfinder_a_stage.sensor_observation),(SELECT count(*) FROM pathfinder_a_stage.sensor_dns_question),(SELECT count(*) FROM pathfinder.sensor_batch_index_completion),(SELECT count(*) FROM pathfinder_a_stage.batch_completion)").Scan(&rows,&children,&legacy,&done);e!=nil||rows!=5||children!=5||legacy!=0||done!=1{t.Fatal(rows,children,legacy,done,e)}
 // Separate least-privilege fixture identity. No actual proof published.
 for _,q:=range []string{"CREATE ROLE pf_stage_test_b NOLOGIN","GRANT USAGE ON SCHEMA pathfinder,pathfinder_a_stage TO pf_stage_test_b","GRANT SELECT ON ALL TABLES IN SCHEMA pathfinder_a_stage TO pf_stage_test_b","GRANT SELECT ON pathfinder.sensor_batch,pathfinder.sensor_segment TO pf_stage_test_b"}{if _,e=conn.Exec(ctx,q);e!=nil{t.Fatal(e)}}
 bc,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer bc.Close(ctx)
 if _,e=bc.Exec(ctx,"SET ROLE pf_stage_test_b; SET default_transaction_read_only=on");e!=nil{t.Fatal(e)}
 v,e:=prepareRelationalBStage(ctx,bc);if e!=nil{t.Fatal(e)}
 // A valid old wire batch in a non-retained test root must never enter
 // the retained A/B authorities, including B's replay path.
 oldDir:=filepath.Join(t.TempDir(),"ready");if e=os.Mkdir(oldDir,0750);e!=nil{t.Fatal(e)}
 oldStore,e:=sensoringest.OpenReadyCustodyV6(oldDir);if e!=nil{t.Fatal(e)}
 oldRaw,e:=v6.Encode(o);if e!=nil{t.Fatal(e)}
 oldBatch:=sensoringest.Batch{SensorID:sensorID,Stream:sensoringest.Observations,SchemaVersion:"6",BatchID:"reject-v6",Payload:append(oldRaw,'\n')}
 if _,e=oldStore.Preserve(oldBatch);e!=nil{t.Fatal(e)}
 oldKey,e:=sensoringest.ReadyKey(sensorID,oldBatch.Stream,oldBatch.BatchID);if e!=nil{t.Fatal(e)}
 if _,e=a.commitDirectFixture(ctx,oldDir,oldKey,sensor,2,liveProjectionSourceBytes);e==nil{t.Fatal("A admitted V6")}
 if _,e=v.verify(ctx,oldDir,oldKey,sensor,2,liveProjectionSourceBytes);e==nil{t.Fatal("B admitted V6")}
 if _,e=v.reclaimedProof(ctx,oldDir,oldDir,oldKey,sensor);e==nil{t.Fatal("B replay admitted V6")}
 root:=filepath.Join(t.TempDir(),"proof");if e=os.Mkdir(root,0750);e!=nil{t.Fatal(e)}
 if e=v.verifyAndPublish(ctx,dir,root,key,sensor,2,liveProjectionSourceBytes);e!=nil{t.Fatal(e)}
 receipt,e:=sensoringest.ReadReadyReceipt(dir,key);if e!=nil{t.Fatal(e)}
 if _,e=sensoringest.ReadCorrelationVerificationProof(root,key,receipt);e!=nil{t.Fatal(e)}
 if _,e=os.Stat(filepath.Join(root,key+sensoringest.VerifiedSuffix));!os.IsNotExist(e){t.Fatal("legacy proof created",e)}
 if _,e=bc.Exec(ctx,"UPDATE pathfinder_a_stage.sensor_observation SET interface_name='tampered'");e==nil{t.Fatal("B could mutate")}
 if _,e=conn.Exec(ctx,"UPDATE pathfinder_a_stage.sensor_dns_question SET question_name='tampered.invalid'");e!=nil{t.Fatal(e)}
 if _,e=v.verify(ctx,dir,key,sensor,2,liveProjectionSourceBytes);e==nil{t.Fatal("B accepted changed DNS")}
 if _,e=conn.Exec(ctx,"UPDATE pathfinder_a_stage.sensor_dns_question SET question_name='example.org'");e!=nil{t.Fatal(e)}
 if _,e=v.verify(ctx,dir,key,sensor,2,liveProjectionSourceBytes);e!=nil{t.Fatal(e)}
 if _,e=conn.Exec(ctx,"INSERT INTO pathfinder_a_stage.sensor_observation_control(observation_at,observation_id,vlan_count,fragment_present) SELECT observed_at,observation_id,0,false FROM pathfinder_a_stage.sensor_observation LIMIT 1");e!=nil{t.Fatal(e)}
 if _,e=v.verify(ctx,dir,key,sensor,2,liveProjectionSourceBytes);e==nil{t.Fatal("B accepted unexpected control child on V7 original")}
}

func retainedFixtureV7(o v5.Observation)([]byte,error){
 base,e:=v6.FromV5(o);if e!=nil{return nil,e}
 r:=v7.Record{Record:base};r.SchemaVersion=v7.Version
 return v7.AppendCanonical(nil,r)
}
func preserveRetainedObservationFixture(ctx context.Context,s *sensoringest.ReadyCustody,b sensoringest.Batch)(sensoringest.CustodyReceipt,error){
 sum:=sha256.Sum256(b.Payload);digest:=hex.EncodeToString(sum[:])
 d:=bulk.Descriptor{SensorID:b.SensorID,Stream:string(b.Stream),SchemaVersion:b.SchemaVersion,BatchID:b.BatchID,PayloadSHA256:digest,PayloadBytes:len(b.Payload),RecordCount:bytes.Count(b.Payload,[]byte{'\n'}),Encoding:"identity",EncodedSHA256:digest,EncodedBytes:len(b.Payload)}
 p,e:=bulk.BuildPlan(bulk.Manifest{Members:[]bulk.Descriptor{d}},bulk.MaxWireBytes);if e!=nil{return sensoringest.CustodyReceipt{},e}
 r,e:=s.PreserveBulk(ctx,bytes.NewReader(b.Payload),p);if e!=nil{return sensoringest.CustodyReceipt{},e};return r[0],nil
}
