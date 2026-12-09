package sensorc1
import(
 "context"
 "os"
 "path/filepath"
 "testing"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/jackc/pgx/v5"
)
func TestRelationalCIndividualPostgres(t *testing.T){
 dsn:=os.Getenv("PF_A_STAGE_DSN");if dsn==""{t.Skip("disposable fixture required")}
 ctx:=context.Background();conn,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer conn.Close(ctx)
 sensor:=LiveSensor{SensorID:sensorID,SensorUUID:sensorUUID}
 a,e:=prepareRelationalAStage(ctx,conn);if e!=nil{t.Fatal(e)}
 bc,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer bc.Close(ctx)
 if _,e=bc.Exec(ctx,"SET ROLE pf_stage_test_b; SET default_transaction_read_only=on");e!=nil{t.Fatal(e)}
 v,e:=prepareRelationalBStage(ctx,bc);if e!=nil{t.Fatal(e)}
 c,e:=prepareRelationalCStage(ctx,conn);if e!=nil{t.Fatal(e)}
 dir,root:=filepath.Join(t.TempDir(),"ready"),filepath.Join(t.TempDir(),"proof")
 for _,p:=range []string{dir,root}{if e=os.Mkdir(p,0750);e!=nil{t.Fatal(e)}}
 store,e:=sensoringest.OpenReadyCustodyV6(dir);if e!=nil{t.Fatal(e)}
 inputs:=[]struct{stream sensoringest.Stream;version,raw,parent,id string;children []string}{
 {sensoringest.Conntrack,"1",`{"schema_version":"1","record_type":"conntrack_event","observed_at":"2026-11-20T10:00:00Z","timestamp_source":"userspace_receive","event_type":"new","id":42,"original":{"protocol":"tcp","protocol_number":6,"source_ip":"192.0.2.1","destination_ip":"192.0.2.2","source_port":12345,"destination_port":443},"reply":{},"original_counters":{"present":true,"packets":18446744073709551615,"bytes":0},"reply_counters":{},"unreplied":true}`,"sensor_conntrack_event","event_id",[]string{}},
 {sensoringest.Identity,"1",`{"schema_version":"1","record_type":"endpoint_identity_snapshot","observed_at":"2026-11-20T10:00:00Z","expected_interval_seconds":60,"source":"dnsmasq","source_path":"/run/dnsmasq","endpoints":[{"ip":"192.0.2.3","mac":"aa:bb:cc:dd:ee:ff","hostname":"test","fqdn":"test.example","lease_expires_at":"2026-11-20T11:00:00.123456789Z"}]}`,"sensor_identity_snapshot","snapshot_id",[]string{"sensor_identity_endpoint"}},
 {sensoringest.Health,"2",`{"schema_version":"2","record_type":"sensor_health","observed_at":"2026-11-20T10:00:00Z","expected_interval_seconds":60,"capture":{"started_at":"2026-11-20T09:00:00.123456789Z","interfaces":[{"interface":"br0","kernel_drops":42}]},"conntrack":{"started_at":"2026-11-20T09:00:00Z"},"identity":{"snapshots_written":5},"storage":{"stats":{"active_bytes":123}},"producer_lifecycle":[{"stream":"observations","state":"running","since":"2026-11-20T09:00:00.123456789Z","pressure_retries":8}]}`,"sensor_health","health_id",[]string{"sensor_health_interface","sensor_health_storage","sensor_health_lifecycle"}},
 }
 for _,in:=range inputs{t.Run(string(in.stream),func(t *testing.T){
  batch:=sensoringest.Batch{SensorID:sensor.SensorID,Stream:in.stream,SchemaVersion:in.version,BatchID:"c-individual-"+string(in.stream),Payload:[]byte(in.raw+"\n"+in.raw+"\n")}
  if _,e:=store.Preserve(batch);e!=nil{t.Fatal(e)}
  key,e:=sensoringest.ReadyKey(sensor.SensorID,in.stream,batch.BatchID);if e!=nil{t.Fatal(e)}
  if _,e=a.commit(ctx,dir,key,sensor,1,liveProjectionSourceBytes);e!=nil{t.Fatal(e)}
  if _,e=c.commit(ctx,dir,root,key,sensor);e==nil{t.Fatal("C accepted without B")}
  if e=v.verifyAndPublish(ctx,dir,root,key,sensor,1,liveProjectionSourceBytes);e!=nil{t.Fatal(e)}
  meta,e:=sensoringest.ReadReadyReceipt(dir,key);if e!=nil{t.Fatal(e)}
  plan,e:=liveOriginalPlan(meta,key,sensor);if e!=nil{t.Fatal(e)}
  // Missing retained partition is a retryable transaction failure, not
  // acceptance. No completion may survive.
  if _,e=c.commit(ctx,dir,root,key,sensor);e==nil{t.Fatal("C accepted without destination")}
  var completed bool
  if e=conn.QueryRow(ctx,"SELECT EXISTS(SELECT 1 FROM pathfinder_c_retained.batch_completion WHERE batch_id=$1::uuid)",plan.BatchUUID).Scan(&completed);e!=nil||completed{t.Fatal(completed,e)}
  for _,name:=range append([]string{in.parent},in.children...){
   if _,e=conn.Exec(ctx,"CREATE TABLE pathfinder_c_retained."+name+"_fixture PARTITION OF pathfinder_c_retained."+name+" DEFAULT");e!=nil{t.Fatal(name,e)}
  }
  got,e:=c.commit(ctx,dir,root,key,sensor);if e!=nil||got.Summarized!=0||got.Individual!=2||got.Replay{t.Fatal(got,e)}
  again,e:=c.commit(ctx,dir,root,key,sensor);if e!=nil||!again.Replay||again.Individual!=2{t.Fatal(again,e)}
  exact:=func(source,target string){
   t.Helper();var equal bool
   q:="SELECT NOT EXISTS(("+source+" EXCEPT ALL "+target+") UNION ALL ("+target+" EXCEPT ALL "+source+"))"
   if e=conn.QueryRow(ctx,q,plan.BatchUUID).Scan(&equal);e!=nil||!equal{t.Fatal(equal,e,q)}
  }
  exact("SELECT * FROM pathfinder_a_stage."+in.parent+" WHERE batch_id=$1::uuid","SELECT * FROM pathfinder_c_retained."+in.parent+" WHERE batch_id=$1::uuid")
  for _,name:=range in.children{
   exact("SELECT d.*,p.observed_at FROM pathfinder_a_stage."+name+" d JOIN pathfinder_a_stage."+in.parent+" p USING("+in.id+") WHERE p.batch_id=$1::uuid","SELECT d.* FROM pathfinder_c_retained."+name+" d JOIN pathfinder_c_retained."+in.parent+" p ON d.parent_observed_at=p.observed_at AND d."+in.id+"=p."+in.id+" WHERE p.batch_id=$1::uuid")
  }
 })}
}
