package sensorc1
import(
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "os"
 "path/filepath"
 "testing"
 "time"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
 v7 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv7"
 protocol "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationprotocol"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
 "github.com/jackc/pgx/v5"
)
func TestRelationalCV7Postgres(t *testing.T){
 dsn:=os.Getenv("PF_A_STAGE_DSN");if dsn==""{t.Skip("disposable fixture required")}
 ctx:=context.Background();conn,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer conn.Close(ctx)
 var names []string
 if e=conn.QueryRow(ctx,"SELECT pathfinder_c_retained.v7_children()").Scan(&names);e!=nil{t.Fatal(e)}
 for _,name:=range names{
  if _,e=conn.Exec(ctx,"CREATE TABLE pathfinder_c_retained."+name+"_fixture PARTITION OF pathfinder_c_retained."+name+" DEFAULT");e!=nil{t.Fatal(name,e)}
 }
 sensor:=LiveSensor{SensorID:sensorID,SensorUUID:sensorUUID}
 a,e:=prepareRelationalAStage(ctx,conn);if e!=nil{t.Fatal(e)}
 bc,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer bc.Close(ctx)
 if _,e=bc.Exec(ctx,"SET ROLE pf_stage_test_b; SET default_transaction_read_only=on");e!=nil{t.Fatal(e)}
 v,e:=prepareRelationalBStage(ctx,bc);if e!=nil{t.Fatal(e)}
 c,e:=prepareRelationalCStage(ctx,conn);if e!=nil{t.Fatal(e)}
 ready,root,croot:=filepath.Join(t.TempDir(),"ready"),filepath.Join(t.TempDir(),"proof"),filepath.Join(t.TempDir(),"completion")
 for _,p:=range []string{ready,root,croot}{if e=os.Mkdir(p,0750);e!=nil{t.Fatal(e)}}
 store,e:=sensoringest.OpenReadyCustodyV7(ready);if e!=nil{t.Fatal(e)}
 day:=time.Date(2026,12,7,12,0,0,0,time.UTC);var raw []byte
 for i:=0;i<3;i++{
  rec:=v6.Record{SchemaVersion:v6.Version,SensorID:sensor.SensorID,Kind:"other_l2",Ethernet:v5.Ethernet{EtherType:"lldp"}}
  data,x:=v7.AppendNative(nil,&rec,protocol.FrameProtocols{State:protocol.Complete,LLDP:&protocol.LLDP{State:protocol.Truncated,TLVs:[]protocol.LLDPTLV{}}},day.Add(time.Duration(i)*time.Second));if x!=nil{t.Fatal(x)}
  raw=append(raw,data...);raw=append(raw,'\n')
 }
 sum:=sha256.Sum256(raw);digest:=hex.EncodeToString(sum[:])
 d:=bulk.Descriptor{SensorID:sensor.SensorID,Stream:"observations",SchemaVersion:"7",BatchID:"c-stage-v7",PayloadSHA256:digest,PayloadBytes:len(raw),RecordCount:3,Encoding:"identity",EncodedSHA256:digest,EncodedBytes:len(raw)}
 bp,e:=bulk.BuildPlan(bulk.Manifest{Members:[]bulk.Descriptor{d}},bulk.MaxWireBytes);if e!=nil{t.Fatal(e)}
 if _,e=store.PreserveBulk(ctx,bytes.NewReader(raw),bp);e!=nil{t.Fatal(e)}
 key,e:=sensoringest.ReadyKey(sensor.SensorID,sensoringest.Observations,d.BatchID);if e!=nil{t.Fatal(e)}
 if _,e=a.commit(ctx,ready,key,sensor,2,liveProjectionSourceBytes);e!=nil{t.Fatal(e)}
 if e=v.verifyAndPublish(ctx,ready,root,key,sensor,2,liveProjectionSourceBytes);e!=nil{t.Fatal(e)}
 got,e:=c.commit(ctx,ready,root,key,sensor);if e!=nil||got.Summarized!=0||got.Individual!=3||got.Replay{t.Fatal(got,e)}
 again,e:=c.commit(ctx,ready,root,key,sensor);if e!=nil||!again.Replay{t.Fatal(again,e)}
 meta,e:=sensoringest.ReadReadyReceipt(ready,key);if e!=nil{t.Fatal(e)}
 plan,e:=liveOriginalPlan(meta,key,sensor);if e!=nil{t.Fatal(e)}
 var n int;var equal bool
 if e=conn.QueryRow(ctx,"SELECT count(*) FROM pathfinder_c_retained.observation_event WHERE batch_id=$1::uuid",plan.BatchUUID).Scan(&n);e!=nil||n!=3{t.Fatal(n,e)}
 for _,name:=range names{
  q:="SELECT NOT EXISTS((SELECT d.* FROM pathfinder_a_stage."+name+" d JOIN pathfinder_a_stage.sensor_observation o ON d.observation_at=o.observed_at AND d.observation_id=o.observation_id WHERE o.batch_id=$1::uuid EXCEPT ALL SELECT * FROM pathfinder_c_retained."+name+") UNION ALL (SELECT * FROM pathfinder_c_retained."+name+" EXCEPT ALL SELECT d.* FROM pathfinder_a_stage."+name+" d JOIN pathfinder_a_stage.sensor_observation o ON d.observation_at=o.observed_at AND d.observation_id=o.observation_id WHERE o.batch_id=$1::uuid))"
  if e=conn.QueryRow(ctx,q,plan.BatchUUID).Scan(&equal);e!=nil||!equal{t.Fatal(name,equal,e)}
 }
 var contract string
 if e=conn.QueryRow(ctx,"SELECT pathfinder_c_retained.retained_contract()").Scan(&contract);e!=nil{t.Fatal(e)}
 if e=c.publishCommitted(ctx,ready,root,croot,key,contract,sensor);e!=nil{t.Fatal(e)}
 reclaimer,e:=prepareRelationalAReclaimer(ctx,conn);if e!=nil{t.Fatal(e)}
 cleaned,e:=reclaimer.reclaim(ctx,ready,root,croot,key,contract,sensor);if e!=nil||cleaned.Removed!=3{t.Fatal(cleaned,e)}
 if e=conn.QueryRow(ctx,"SELECT count(*) FROM pathfinder_a_stage.sensor_observation WHERE batch_id=$1::uuid",plan.BatchUUID).Scan(&n);e!=nil||n!=0{t.Fatal(n,e)}
 if e=conn.QueryRow(ctx,"SELECT count(*) FROM pathfinder_c_retained.observation_event WHERE batch_id=$1::uuid",plan.BatchUUID).Scan(&n);e!=nil||n!=3{t.Fatal(n,e)}
}
