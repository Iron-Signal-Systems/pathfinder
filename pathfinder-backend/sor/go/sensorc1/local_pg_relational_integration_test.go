//go:build pathfinder_pg18_integration

package sensorc1

import(
 "context"
 "fmt"
 "os"
 "path/filepath"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
)
func TestActualPostgres18RelationalOnly(t *testing.T){
 requireIntegration(t)
 if os.Getenv("RUNNER_TEMP")==""{t.Fatal("native socket not configured")}
 socket:=filepath.Join(os.Getenv("RUNNER_TEMP"),"pathfinder-pg18-socket")
 ctx,cancel:=context.WithTimeout(context.Background(),60*time.Second);defer cancel()
 sensor:=LiveSensor{SensorID:"ci-relational",SensorUUID:sensorsor.ID("ci-relational-sensor",sensorUUID)}
 pgAdminIntegration(t,fmt.Sprintf("INSERT INTO pathfinder.sensor(sensor_id,sensor_key,sensor_type,display_name) VALUES ('%s','%s','unifi','Relational test');",sensor.SensorUUID,sensor.SensorID))
 dir:=filepath.Join(t.TempDir(),"ready")
 if err:=os.Mkdir(dir,0750);err!=nil{t.Fatal(err)}
 if err:=os.Chmod(dir,0750);err!=nil{t.Fatal(err)}
 store,err:=sensoringest.OpenReadyCustodyV6(dir);if err!=nil{t.Fatal(err)}
 w,err:=OpenLocalPGWriter(ctx,socket,"pathfinder_app",CloneWriteAuthorization,true);if err!=nil{t.Fatal(err)}
 defer w.Close(ctx)
 b,err:=OpenLocalPGVerifier(ctx,socket,"pathfinder_c1_verifier",true);if err!=nil{t.Fatal(err)}
 defer b.Close(ctx)
 if old,e:=OpenLocalPGWriter(ctx,socket,"pathfinder_app",CloneWriteAuthorization);e==nil{old.Close(ctx);t.Fatal("old JSON writer accepted new catalog")}
 if old,e:=OpenLocalPGVerifier(ctx,socket,"pathfinder_c1_verifier");e==nil{old.Close(ctx);t.Fatal("old JSON verifier accepted new catalog")}
 o:=v5.New();o.SensorID=sensor.SensorID;o.ObservedAt=time.Date(2026,11,20,10,0,0,123456789,time.UTC)
 o.TimestampSource=v5.TimestampSourceKernelSoftwareNS
 o.Observed.Network.Protocol="tcp";o.Observed.Network.Family="ipv4";o.Observed.Network.SourceIP="192.0.2.1";o.Observed.Network.DestinationIP="192.0.2.2";o.Observed.Network.DSCP=42
 o.Observed.Transport.DestinationPort=443;o.Observed.Transport.TCPFlags=[]string{"SYN","ACK"}
 o.Observed.DNS.Questions=[]v5.DNSQuestion{{Name:"example.org",Type:"A"}}
 o.Observed.DNS.Answers=[]v5.DNSRecord{{Name:"example.org",Type:"A",Class:"IN",TTL:30,Value:"192.0.2.2"}}
 o.Observed.DNS.ResponseAddresses=[]string{"192.0.2.2"}
 o.Observed.TLS.ClientHelloObserved=true;o.Observed.TLS.SNI="example.org"
 o.Enrichment.SourceNames=[]v5.NameRecord{{ObservedAt:o.ObservedAt,Source:"dns",Value:"example.org"}}
 raw,err:=v6.Encode(o);if err!=nil{t.Fatal(err)}
 inputs:=[]struct{stream sensoringest.Stream;version string;raw []byte;tamper string}{
  {sensoringest.Observations,"6",raw,"UPDATE pathfinder.sensor_observation SET ip_dscp=1 WHERE batch_id='%s';"},
  {sensoringest.Conntrack,"1",[]byte(`{"schema_version":"1","record_type":"conntrack_event","observed_at":"2026-11-20T10:00:00Z","timestamp_source":"userspace_receive","event_type":"new","id":42,"original":{"protocol":"tcp","protocol_number":6,"source_ip":"192.0.2.1","destination_ip":"192.0.2.2","source_port":12345,"destination_port":443},"reply":{},"original_counters":{"present":true,"packets":18446744073709551615,"bytes":0},"reply_counters":{},"unreplied":true}`),"UPDATE pathfinder.sensor_conntrack_event SET unreplied=false WHERE batch_id='%s';"},
  {sensoringest.Identity,"1",[]byte(`{"schema_version":"1","record_type":"endpoint_identity_snapshot","observed_at":"2026-11-20T10:00:00Z","expected_interval_seconds":60,"source":"dnsmasq","source_path":"/run/dnsmasq","endpoints":[{"ip":"192.0.2.3","mac":"aa:bb:cc:dd:ee:ff","hostname":"test","fqdn":"test.example","lease_expires_at":"2026-11-20T11:00:00.123456789Z"}]}`),"UPDATE pathfinder.sensor_identity_endpoint SET lease_expires_nanosecond=0 WHERE snapshot_id IN (SELECT snapshot_id FROM pathfinder.sensor_identity_snapshot WHERE batch_id='%s');"},
  {sensoringest.Health,"2",[]byte(`{"schema_version":"2","record_type":"sensor_health","observed_at":"2026-11-20T10:00:00Z","expected_interval_seconds":60,"capture":{"started_at":"2026-11-20T09:00:00.123456789Z","interfaces":[{"interface":"br0","kernel_drops":42}]},"conntrack":{"started_at":"2026-11-20T09:00:00Z"},"identity":{"snapshots_written":5},"storage":{"stats":{"active_bytes":123}},"producer_lifecycle":[{"stream":"observations","state":"running","since":"2026-11-20T09:00:00.123456789Z","pressure_retries":8}]}`),"UPDATE pathfinder.sensor_health_interface SET kernel_drops=0 WHERE health_id IN (SELECT health_id FROM pathfinder.sensor_health WHERE batch_id='%s');"},
 }
 for _,in:=range inputs{t.Run(string(in.stream),func(t *testing.T){
  wire:="relational-"+string(in.stream)
  if _,err:=store.Preserve(sensoringest.Batch{SensorID:sensor.SensorID,Stream:in.stream,SchemaVersion:in.version,BatchID:wire,Payload:append(append([]byte(nil),in.raw...),'\n')});err!=nil{t.Fatal(err)}
  key,err:=sensoringest.ReadyKey(sensor.SensorID,in.stream,wire);if err!=nil{t.Fatal(err)}
  a,err:=PrepareLiveReady(dir,key,sensor,false,true);if err!=nil{t.Fatal(err)}
  proof,err:=PrepareLiveReady(dir,key,sensor,true,true);if err!=nil{t.Fatal(err)}
  result,err:=w.commitBulk(ctx,[]sensorsor.BatchSQL{a});if err!=nil||result.NewRecords!=1||result.CopyCalls<1{t.Fatalf("COPY %+v %v",result,err)}
  if err=b.VerifyCommitted(ctx,proof,time.Millisecond,time.Second);err!=nil{t.Fatal(err)}
  // Reuse this exact B connection across all four distinct table families.
  // Each stream uses the same FETCH row count, including final empty probes.
  // A family-relative cursor name would alias cached result descriptions.
  for repeat:=0;repeat<2;repeat++{
   if err=b.verifyLiveRelational(ctx,dir,key,sensor,2,liveProjectionSourceBytes);err!=nil{t.Fatalf("mixed-family streaming verification %s repeat %d: %v",in.stream,repeat,err)}
  }
  result,err=w.commitBulk(ctx,[]sensorsor.BatchSQL{a});if err!=nil||result.ReplayedBatches!=1||result.CopyCalls!=0{t.Fatalf("replay %+v %v",result,err)}
  pgAdminIntegration(t,fmt.Sprintf(in.tamper,a.BatchUUID))
  if err=b.VerifyCommitted(ctx,proof,time.Millisecond,time.Second);err==nil{t.Fatal("modified typed evidence accepted")}
 })}

 t.Run("bounded-live-copy",func(t *testing.T){
  var payload []byte
  for _,i:=range []int{4,1,5,2,3}{
   sample:=o;sample.ObservedAt=o.ObservedAt.Add(time.Duration(i)*time.Second)
   line,e:=v6.Encode(sample);if e!=nil{t.Fatal(e)}
   payload=append(payload,line...);payload=append(payload,'\n')
  }
  wire:="bounded-live-copy"
  if _,e:=store.Preserve(sensoringest.Batch{SensorID:sensor.SensorID,Stream:sensoringest.Observations,SchemaVersion:"6",BatchID:wire,Payload:payload});e!=nil{t.Fatal(e)}
  key,e:=sensoringest.ReadyKey(sensor.SensorID,sensoringest.Observations,wire);if e!=nil{t.Fatal(e)}
  result,e:=w.commitLiveRelational(ctx,dir,key,sensor,2,liveProjectionSourceBytes)
  if e!=nil||result.NewBatches!=1||result.NewRecords!=5||result.CopyCalls<3{t.Fatalf("stream copy %+v %v",result,e)}
  proof,e:=PrepareLiveReady(dir,key,sensor,true,true);if e!=nil{t.Fatal(e)}
  if e=b.VerifyCommitted(ctx,proof,time.Millisecond,time.Second);e!=nil{t.Fatal(e)}
  if e=b.verifyLiveRelational(ctx,dir,key,sensor,2,liveProjectionSourceBytes);e!=nil{t.Fatal(e)}
  result,e=w.commitLiveRelational(ctx,dir,key,sensor,2,liveProjectionSourceBytes)
  if e!=nil||result.ReplayedBatches!=1||result.ReplayedRecords!=5||result.CopyCalls!=0{t.Fatalf("stream replay %+v %v",result,e)}
  // A missing, changed, or additional child must not be hidden by a
  // projection-window boundary or an entirely empty expected table.
  pgAdminIntegration(t,fmt.Sprintf("UPDATE pathfinder.sensor_dns_question SET question_name='changed.invalid' WHERE observation_id IN (SELECT observation_id FROM pathfinder.sensor_observation WHERE batch_id='%s' AND record_ordinal=3);",proof.BatchUUID))
  if e=b.verifyLiveRelational(ctx,dir,key,sensor,2,liveProjectionSourceBytes);e==nil{t.Fatal("changed middle-window child accepted")}
  pgAdminIntegration(t,fmt.Sprintf("UPDATE pathfinder.sensor_dns_question SET question_name='example.org' WHERE observation_id IN (SELECT observation_id FROM pathfinder.sensor_observation WHERE batch_id='%s' AND record_ordinal=3);",proof.BatchUUID))
  if e=b.verifyLiveRelational(ctx,dir,key,sensor,2,liveProjectionSourceBytes);e!=nil{t.Fatal(e)}
  pgAdminIntegration(t,fmt.Sprintf("INSERT INTO pathfinder.sensor_dns_question(observation_at,observation_id,question_ordinal,question_name,question_type) SELECT observed_at,observation_id,99,'extra.invalid','A' FROM pathfinder.sensor_observation WHERE batch_id='%s' AND record_ordinal=5;",proof.BatchUUID))
  if e=b.verifyLiveRelational(ctx,dir,key,sensor,2,liveProjectionSourceBytes);e==nil{t.Fatal("extra trailing child accepted")}
  pgAdminIntegration(t,fmt.Sprintf("DELETE FROM pathfinder.sensor_dns_question WHERE question_ordinal=99 AND observation_id IN (SELECT observation_id FROM pathfinder.sensor_observation WHERE batch_id='%s');",proof.BatchUUID))
  if e=b.verifyLiveRelational(ctx,dir,key,sensor,2,liveProjectionSourceBytes);e!=nil{t.Fatal(e)}
  pgAdminIntegration(t,fmt.Sprintf("DELETE FROM pathfinder.sensor_dns_question WHERE observation_id IN (SELECT observation_id FROM pathfinder.sensor_observation WHERE batch_id='%s' AND record_ordinal=5);",proof.BatchUUID))
  if e=b.verifyLiveRelational(ctx,dir,key,sensor,2,liveProjectionSourceBytes);e==nil{t.Fatal("missing trailing child accepted")}
 })
 if err=b.VerifyFinalCatalog(ctx);err!=nil{t.Fatal(err)}
}
