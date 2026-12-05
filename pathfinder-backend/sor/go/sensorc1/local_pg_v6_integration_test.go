//go:build pathfinder_pg18_integration

package sensorc1

import(
 "bytes"
 "context"
 "encoding/json"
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
func TestActualPostgres18V6ReadyIndependentProof(t *testing.T){
 requireIntegration(t)
 if os.Getenv("RUNNER_TEMP")==""{t.Fatal("native socket not configured")}
 socket:=filepath.Join(os.Getenv("RUNNER_TEMP"),"pathfinder-pg18-socket")
 ctx,cancel:=context.WithTimeout(context.Background(),60*time.Second);defer cancel()
 sensor:=sensorsor.ID("ci-v6-sensor",sensorUUID)
 name:="ci-v6-test"
 pgAdminIntegration(t,fmt.Sprintf("INSERT INTO pathfinder.sensor (sensor_id,sensor_key,sensor_type,display_name) VALUES ('%s','%s','unifi','V6 test');",sensor,name))
 dir:=filepath.Join(t.TempDir(),"ready")
 if err:=os.Mkdir(dir,0750);err!=nil{t.Fatal(err)}
 if err:=os.Chmod(dir,0750);err!=nil{t.Fatal(err)}
 store,err:=sensoringest.OpenReadyCustodyV6(dir);if err!=nil{t.Fatal(err)}
 o:=v5.New();o.SensorID=name;o.ObservedAt=time.Date(2026,11,20,10,0,0,123456789,time.UTC)
 o.Observed.Network.Protocol="tcp";o.Observed.Network.SourceIP="192.0.2.1";o.Observed.Transport.DestinationPort=443
 o.Observed.DNS.Questions=[]v5.DNSQuestion{{Name:"example.org",Type:"A"}}
 o.Observed.DNS.Answers=[]v5.DNSRecord{{Name:"example.org",Type:"A",Class:"IN",TTL:30,Value:"192.0.2.2"}}
 raw,err:=v6.Encode(o);if err!=nil{t.Fatal(err)}
 payload:=append(append([]byte{},raw...),'\n')
 wire:="ci-v6-ready"
 batchID:=sensorsor.ID("ci-v6-batch",sensor,wire)
 receipt,err:=store.Preserve(sensoringest.Batch{SensorID:name,Stream:sensoringest.Observations,SchemaVersion:"6",BatchID:wire,Payload:payload});if err!=nil{t.Fatal(err)}
 key,err:=sensoringest.ReadyKey(name,sensoringest.Observations,wire);if err!=nil{t.Fatal(err)}
 roster:=LocalFrozenRoster{SensorID:name,SensorUUID:sensor}
 seg:=&localReadySegment{LocalFrozenSegment:LocalFrozenSegment{RelativePath:"observations-v6.jsonl.gz",SHA256:receipt.SHA256,StoredBytes:int64(len(payload)),Records:1,SchemaVersion:"6"},stream:sensoringest.Observations,id:sensorsor.ID("ci-v6-segment",sensor),version:"6",receiverDir:dir}
 item:=receiverReadyOriginal{segment:seg,key:key,batch:localReadyBatch{LocalFrozenBatch:LocalFrozenBatch{UUID:batchID,WireID:wire,SHA256:receipt.SHA256,Bytes:len(payload),Records:1},start:1}}
 plan,err:=prepareReceiverReady(roster,item);if err!=nil{t.Fatal(err)}
 writer,err:=OpenLocalPGWriter(ctx,socket,"pathfinder_app",CloneWriteAuthorization);if err!=nil{t.Fatal(err)}
 defer writer.Close(context.Background())
 if _,err=writer.commitBulk(ctx,[]sensorsor.BatchSQL{plan});err!=nil{t.Fatal(err)}
 // B independently reads and hashes READY again, uses the offline
 // roundtrip oracle and the established V5 projector, not A's V6 plan.
 meta,original,err:=sensoringest.ReadReady(dir,key);if err!=nil{t.Fatal(err)}
 if meta.SHA256!=receipt.SHA256||!bytes.Equal(original,payload){t.Fatal("source custody differs")}
 _,restored,err:=v6.DecodeCanonical(bytes.TrimSuffix(original,[]byte{'\n'}),name);if err!=nil{t.Fatal(err)}
 old,err:=json.Marshal(restored);if err!=nil{t.Fatal(err)}
 expected:=sensorsor.NewNative()
 if err=expected.AppendValidatedNative("observations",sensorsor.Context{SensorUUID:sensor,BatchUUID:batchID,StartOrdinal:1},1,old,name);err!=nil{t.Fatal(err)}
 parent:=expected.Tables["sensor_observation"]
 parent.NativeRows[0][len(parent.Names)-1]=json.RawMessage(bytes.TrimSuffix(original,[]byte{'\n'}))
 proof:=plan;proof.Evidence=expected
 verifier,err:=OpenLocalPGVerifier(ctx,socket,"pathfinder_c1_verifier");if err!=nil{t.Fatal(err)}
 defer verifier.Close(context.Background())
 if err=verifier.VerifyCommitted(ctx,proof,time.Millisecond,time.Second);err!=nil{t.Fatal(err)}
 result,err:=writer.commitBulk(ctx,[]sensorsor.BatchSQL{plan});if err!=nil||result.ReplayedBatches!=1||result.CopyCalls!=0{t.Fatal(result,err)}
 pgAdminIntegration(t,fmt.Sprintf("UPDATE pathfinder.sensor_dns_question SET question_name='tampered.invalid' WHERE observation_id IN (SELECT observation_id FROM pathfinder.sensor_observation WHERE batch_id='%s');",batchID))
 if err=verifier.VerifyCommitted(ctx,proof,time.Millisecond,time.Second);err==nil{t.Fatal("changed V6 DNS child accepted")}
}
