package sensorc1

import(
 "context"
 "bytes"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "os"
 "path/filepath"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/retention"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
 "github.com/jackc/pgx/v5"
)

func wirelessOriginalFixture(t *testing.T,dir,id string,raw []byte,count int,first,last int64) (string,sensoringest.ReadyReceipt){
 t.Helper()
 h:=sha256.Sum256(raw)
 m:=sensoringest.ReadyReceipt{Format:sensoringest.ReadyFormat,CustodyReceipt:sensoringest.CustodyReceipt{SensorID:"wireless-original-fixture",Stream:"wifi",BatchID:id,SHA256:hex.EncodeToString(h[:]),RecordCount:count},SchemaVersion:"1",PayloadBytes:len(raw),PreservedAt:time.Now().UTC(),FirstObservedAt:time.Unix(0,first).UTC(),LastObservedAt:time.Unix(0,last).UTC()}
 key,e:=sensoringest.ReadyKey(m.SensorID,m.Stream,m.BatchID);if e!=nil{t.Fatal(e)}
 body,e:=json.Marshal(m);if e!=nil{t.Fatal(e)}
 for name,data:=range map[string][]byte{".ndjson":raw,".ready.json":body,".receipt.json":body}{
  path:=filepath.Join(dir,key+name);if e=os.WriteFile(path,data,0440);e!=nil{t.Fatal(e)};if e=os.Chmod(path,0440);e!=nil{t.Fatal(e)}
 }
 return key,m
}
func TestWirelessWholeOriginalCandidate(t *testing.T){
 dsn:=os.Getenv("PATHFINDER_WIRELESS_TEST_DSN");if dsn==""{t.Skip("disposable CI PostgreSQL required")}
 ctx,cancel:=context.WithTimeout(context.Background(),60*time.Second);defer cancel()
 c,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer c.Close(context.Background())
 var db string;var count int64
 if e=c.QueryRow(ctx,"SELECT current_database(),(SELECT count(*) FROM pathfinder.sensor_batch)").Scan(&db,&count);e!=nil||db!="pathfinder_c1_clone"||count!=0{t.Fatal("empty disposable fixture required",db,count,e)}
 // This last CI test uses a disposable container database. The changes
 // below are fixture-only, not part of the staged schema or a migration.
 exec:=func(q string){t.Helper();if _,e:=c.Exec(ctx,q);e!=nil{t.Fatal(e)}}
 // CI applies the actual wireless role and admission migration first.
 var activated bool
 if e=c.QueryRow(ctx,"SELECT EXISTS(SELECT 1 FROM pg_constraint WHERE conrelid='pathfinder.sensor_batch'::regclass AND conname='sensor_batch_wire_schema_wireless_check' AND convalidated)").Scan(&activated);e!=nil||!activated{t.Fatal("wireless migration required",e)}
 exec("INSERT INTO pathfinder.sensor(sensor_id,sensor_key,sensor_type,display_name) VALUES('00000000-0000-0000-0000-000000000011','wireless-original-fixture','fixture','fixture')")
 exec("CREATE TABLE pathfinder.sensor_wifi_original_fixture PARTITION OF pathfinder.sensor_wifi_observation FOR VALUES FROM ('1970-01-01') TO ('1970-01-02')")
 sensor:=LiveSensor{SensorID:"wireless-original-fixture",SensorUUID:"00000000-0000-0000-0000-000000000011"}
 r:=w.WiFiRecord{SchemaVersion:1,SensorID:sensor.SensorID,CaptureInstance:"epoch",InterfaceName:"wlan0",CaptureMethod:"passive_frame",TimestampSource:"driver_clock",Kind:"beacon",DecodeState:"complete",WindowSeconds:300,Count:3000,FirstNS:1,LastNS:2}
 a,e:=w.Encode(r);if e!=nil{t.Fatal(e)}
 r.FirstNS=3;r.LastNS=4;r.Count=7
 z,e:=w.Encode(r);if e!=nil{t.Fatal(e)}
 raw:=append(append(append([]byte{},a...),'\n'),z...);raw=append(raw,'\n')
 dir:=t.TempDir();key,_:=wirelessOriginalFixture(t,dir,"original",raw,2,1,4)
 state:=t.TempDir();if e=os.Chmod(state,0700);e!=nil{t.Fatal(e)}
 checkpoint:=filepath.Join(state,key+wirelessCandidateSuffix)
 if e=verifyAndCheckpointWirelessCandidate[w.WiFiFacts](ctx,c,dir,key,state,sensor,1);e==nil{t.Fatal("checkpoint before A")}
 if _,e=os.Stat(checkpoint);!os.IsNotExist(e){t.Fatal("checkpoint created before verification",e)}
 if _,e=verifyWirelessOriginalCandidate[w.WiFiFacts](ctx,c,dir,key,sensor,1);e==nil{t.Fatal("B accepted before A")}
 if replay,e:=commitWirelessOriginalCandidate[w.WiFiFacts](ctx,c,dir,key,sensor,1);e!=nil||replay{t.Fatal(replay,e)}
 if replay,e:=commitWirelessOriginalCandidate[w.WiFiFacts](ctx,c,dir,key,sensor,1);e!=nil||!replay{t.Fatal(replay,e)}
 if _,e=verifyWirelessOriginalCandidate[w.WiFiFacts](ctx,c,dir,key,sensor,2);e!=nil{t.Fatal(e)}
 if e=verifyAndCheckpointWirelessCandidate[w.WiFiFacts](ctx,c,dir,key,state,sensor,2);e!=nil{t.Fatal(e)}
 if e=verifyAndCheckpointWirelessCandidate[w.WiFiFacts](ctx,c,dir,key,state,sensor,1);e!=nil{t.Fatal("checkpoint replay",e)}
 info,e:=os.Stat(checkpoint);if e!=nil||info.Mode().Perm()!=0600||info.Size()!=65{t.Fatal("checkpoint not durable format",e)}
 if _,e=os.Stat(filepath.Join(state,key+sensoringest.VerifiedSuffix));!os.IsNotExist(e){t.Fatal("candidate published retirement proof",e)}
 var obs,facts,complete int64
 if e=c.QueryRow(ctx,"SELECT (SELECT count(*) FROM pathfinder.sensor_wifi_observation),(SELECT count(*) FROM pathfinder.sensor_wifi_fact),(SELECT count(*) FROM pathfinder.sensor_batch_index_completion)").Scan(&obs,&facts,&complete);e!=nil||obs!=2||facts!=1||complete!=1{t.Fatal(obs,facts,complete,e)}
 // First source window has already reached SQL when the final canonical
 // record fails. The entire original transaction must disappear.
 bad:=append(append([]byte{},a...),'\n');bad=append(bad,[]byte("{}\n")...)
 badKey,_:=wirelessOriginalFixture(t,dir,"bad-original",bad,2,1,4)
 if _,e=commitWirelessOriginalCandidate[w.WiFiFacts](ctx,c,dir,badKey,sensor,1);e==nil{t.Fatal("invalid original accepted")}
 if e=c.QueryRow(ctx,"SELECT (SELECT count(*) FROM pathfinder.sensor_batch),(SELECT count(*) FROM pathfinder.sensor_wifi_observation),(SELECT count(*) FROM pathfinder.sensor_batch_index_completion)").Scan(&count,&obs,&complete);e!=nil||count!=1||obs!=2||complete!=1{t.Fatal("partial original survived",count,obs,complete,e)}
 exec("UPDATE pathfinder.sensor_wifi_observation SET report_count=3001 WHERE source_ordinal=1")
 if _,e=verifyWirelessOriginalCandidate[w.WiFiFacts](ctx,c,dir,key,sensor,1);e==nil{t.Fatal("B accepted modified evidence")}
 if e=verifyAndCheckpointWirelessCandidate[w.WiFiFacts](ctx,c,dir,key,state,sensor,1);e==nil{t.Fatal("checkpoint bypassed fresh B verification")}
 // Restore the one deliberately corrupted fixture value. Create a real
 // isolated receiver root and preserve another valid original with a
 // different stable ID and an exact BSSID/SSID claim.
 exec("UPDATE pathfinder.sensor_wifi_observation SET report_count=3000 WHERE source_ordinal=1")
 root,proof:=t.TempDir(),t.TempDir()
 for _,d:=range []string{root,proof}{if e=os.Chmod(d,0750);e!=nil{t.Fatal(e)}}
 receiver,e:=sensoringest.OpenWirelessCandidateCustody(root);if e!=nil{t.Fatal(e)}
 // A's original receipt remains in dir; recreate it in the actual
 // isolated receiver before verifying and retiring it there. Use the
 // exact existing receipt bytes (the original fixture timestamp).
 m,e:=sensoringest.ReadReadyReceipt(dir,key);if e!=nil{t.Fatal(e)}
 for _,suffix:=range []string{".ndjson",".ready.json",".receipt.json"}{
  body,e:=os.ReadFile(filepath.Join(dir,key+suffix));if e!=nil{t.Fatal(e)}
  if e=os.WriteFile(filepath.Join(root,key+suffix),body,0440);e!=nil{t.Fatal(e)}
 }
 if e=verifyAndAuthorizeWirelessCandidate[w.WiFiFacts](ctx,c,root,key,state,proof,sensor,1);e!=nil{t.Fatal(e)}
 if n,e:=receiver.ReapVerified(proof);e!=nil||n!=1{t.Fatal(n,e)}
 if retired,e:=sensoringest.ReadRetiredReceipt(root,key);e!=nil||retired!=m{t.Fatal("retired receipt changed",e)}
 bssid,ssid:="02:11:22:33:44:55","4c6162"
 r.Facts.BSSID=&bssid;r.Facts.SSIDHex=&ssid
 r.FirstNS=5;r.LastNS=6;r.Count=3000
 line,e:=w.Encode(r);if e!=nil{t.Fatal(e)}
 payload:=append(line,'\n');sum:=sha256.Sum256(payload);digest:=hex.EncodeToString(sum[:])
 d:=bulk.Descriptor{SensorID:sensor.SensorID,Stream:"wifi",SchemaVersion:"1",BatchID:"correlation-original",PayloadSHA256:digest,PayloadBytes:len(payload),RecordCount:1,Encoding:"identity",EncodedSHA256:digest,EncodedBytes:len(payload)}
 if _,e=receiver.PreserveWirelessCandidate(ctx,d,bytes.NewReader(payload));e!=nil{t.Fatal(e)}
 k,e:=sensoringest.ReadyKey(d.SensorID,sensoringest.Stream(d.Stream),d.BatchID);if e!=nil{t.Fatal(e)}
 if e=verifyAndAuthorizeWirelessCandidate[w.WiFiFacts](ctx,c,root,k,state,proof,sensor,1);e==nil{t.Fatal("proof before A")}
 exec("SET ROLE pf_wireless_test_a")
 receipt,e:=sensoringest.ReadReadyReceipt(root,k);if e!=nil{t.Fatal(e)}
 if done,e:=processWirelessA(ctx,c,root,k,sensor,receipt);e!=nil||!done{t.Fatal(done,e)}
 exec("RESET ROLE")
 exec("SET ROLE pf_wireless_test_b")
 if done,e:=processWirelessB(ctx,c,root,k,sensor,receipt);e!=nil||!done{t.Fatal(done,e)}
 if _,e=c.Exec(ctx,"UPDATE pathfinder.sensor_wifi_observation SET report_count=1");e==nil{t.Fatal("B gained write privilege")}
 exec("RESET ROLE")
 if e=publishLiveProof(LiveOptions{WirelessAdmission:true,Side:"b",VerificationRoot:proof},k,receipt);e!=nil{t.Fatal(e)}
 if n,e:=receiver.ReapVerified(proof);e!=nil||n!=1{t.Fatal(n,e)}
 // Complete the four-member historical day (no historical recreation
 // in the normal provisioner). The other source streams are empty.
 exec("CREATE TABLE pathfinder.sensor_classic_original_fixture PARTITION OF pathfinder.sensor_bt_classic_observation FOR VALUES FROM ('1970-01-01') TO ('1970-01-02')")
 exec("CREATE TABLE pathfinder.sensor_ble_original_fixture PARTITION OF pathfinder.sensor_ble_observation FOR VALUES FROM ('1970-01-01') TO ('1970-01-02')")
 exec("CREATE TABLE pathfinder_correlation.wireless_original_hourly_fixture PARTITION OF pathfinder_correlation.wireless_hourly_relationship FOR VALUES FROM ('1970-01-01') TO ('1970-01-02')")
 settings:=retention.MaintenanceSettings{Policy:retention.Policy{FastDays:2,WarmCutoffDays:7,ColdExpirationEnabled:true,ColdExpirationDays:90},FastSpace:"pg_default",WarmSpace:"pf_wireless_ci_warm",ColdSpace:"pf_wireless_ci_cold",AheadDays:0,MaxMovesPerPass:1,MaxExpirationsPerPass:0,BatchLimit:100,CorrelationBatchesPerPass:10}
 var maintenance retention.WirelessMaintenanceState
 report,e:=retention.RunWirelessCandidatePass(ctx,c,root,settings,&maintenance);if e!=nil||report.Correlated!=2||report.SourceRecords!=3||report.RelationshipSightings!=3000{t.Fatal(report,e)}
 var total int64
 if e=c.QueryRow(ctx,"SELECT coalesce(sum(report_count),0)::bigint FROM pathfinder_correlation.wireless_hourly_relationship").Scan(&total);e!=nil||total!=3000{t.Fatal(total,e)}
 settings.MaxExpirationsPerPass=1
 report,e=retention.RunWirelessCandidatePass(ctx,c,root,settings,&maintenance);if e!=nil||report.Correlated!=0||report.Expired!=1{t.Fatal(report,e)}
 if e=c.QueryRow(ctx,"SELECT (SELECT count(*) FROM pathfinder.sensor_wifi_observation),(SELECT count(*) FROM pathfinder_correlation.wireless_hourly_relationship),(SELECT count(*) FROM pathfinder_correlation.wireless_batch_coverage)").Scan(&obs,&total,&complete);e!=nil||obs!=0||total!=0||complete!=2{t.Fatal(obs,total,complete,e)}
 if e=c.QueryRow(ctx,"SELECT count(*) FROM pathfinder.sensor_retention_floor WHERE stream IN ('wifi','bluetooth_classic','bluetooth_le') AND admitted_from='1970-01-02 00:00:00+00'").Scan(&count);e!=nil||count!=3{t.Fatal(count,e)}
 if e=c.QueryRow(ctx,"SELECT (SELECT count(*) FROM pathfinder.sensor_wifi_fact)+(SELECT count(*) FROM pathfinder_correlation.wireless_relationship)").Scan(&count);e!=nil||count!=0{t.Fatal("unreferenced dictionaries retained",count,e)}
 if got,e:=receiver.PreserveWirelessCandidate(ctx,d,bytes.NewReader(payload));e!=nil||!got.AlreadyPreserved{t.Fatal("retired replay after expiry",got,e)}
}
