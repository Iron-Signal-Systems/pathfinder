package sensorc1

import(
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "os"
 "path/filepath"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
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
 exec("ALTER TABLE pathfinder.sensor_segment DROP CONSTRAINT sensor_segment_stream_check")
 exec("ALTER TABLE pathfinder.sensor_batch DROP CONSTRAINT sensor_batch_stream_check")
 exec("ALTER TABLE pathfinder.sensor_batch DROP CONSTRAINT sensor_batch_wire_schema_v6_check")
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
}
