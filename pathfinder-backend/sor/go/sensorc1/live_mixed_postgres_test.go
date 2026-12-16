package sensorc1

import (
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "fmt"
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/retention"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
 "github.com/jackc/pgx/v5"
)

func TestMixedAdmissionPostgres(t *testing.T){
 dsn:=os.Getenv("PF_RETENTION_FIXTURE_DSN");if dsn==""{t.Skip("disposable PostgreSQL fixture not configured")}
 ctx,cancel:=context.WithTimeout(context.Background(),90*time.Second);defer cancel()
 a,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer a.Close(context.Background())
 b,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer b.Close(context.Background())
 var sensor LiveSensor
 sensor.SensorID="retention-test"
 var floor time.Time
 if e=a.QueryRow(ctx,`SELECT sensor_id::text,(SELECT admitted_from FROM pathfinder.sensor_retention_floor WHERE stream='identity') FROM pathfinder.sensor WHERE sensor_key=$1 AND current_database()='pathfinder_c1_clone' AND (SELECT count(*) FROM pathfinder.sensor)=1`,sensor.SensorID).Scan(&sensor.SensorUUID,&floor);e!=nil{t.Fatal("disposable fixture required",e)}
 if !floor.Equal(time.Date(2026,12,7,0,0,0,0,time.UTC)){t.Fatal("unexpected fixture floor",floor)}
 root:=t.TempDir();ready,proof:=filepath.Join(root,"ready"),filepath.Join(root,"proof")
 for _,p:=range []string{ready,proof}{if e=os.Mkdir(p,0750);e!=nil{t.Fatal(e)}}
 store,e:=sensoringest.OpenReadyCustodyV6(ready);if e!=nil{t.Fatal(e)}
 if e=store.EnableSoRRetirement(proof);e!=nil{t.Fatal(e)}
 var raw []byte
 for _,offset:=range []time.Duration{-time.Second,time.Second,-2*time.Second,2*time.Second}{
  raw=append(raw,[]byte(fmt.Sprintf(`{"observed_at":%q,"schema_version":"1","record_type":"endpoint_identity_snapshot","expected_interval_seconds":300,"endpoints":[]}`+"\n",floor.Add(offset).Format(time.RFC3339Nano)))...)
 }
 h:=sha256.Sum256(raw);digest:=hex.EncodeToString(h[:])
 desc:=bulk.Descriptor{SensorID:sensor.SensorID,Stream:"identity",SchemaVersion:"1",BatchID:"retention-mixed-fixture",PayloadSHA256:digest,PayloadBytes:len(raw),RecordCount:4,Encoding:"identity",EncodedSHA256:digest,EncodedBytes:len(raw)}
 bp,e:=bulk.BuildPlan(bulk.Manifest{Members:[]bulk.Descriptor{desc}},bulk.MaxWireBytes);if e!=nil{t.Fatal(e)}
 if _,e=store.PreserveBulk(ctx,bytes.NewReader(raw),bp);e!=nil{t.Fatal(e)}
 key,e:=sensoringest.ReadyKey(sensor.SensorID,sensoringest.Identity,desc.BatchID);if e!=nil{t.Fatal(e)}
 meta,e:=sensoringest.ReadReadyReceipt(ready,key);if e!=nil{t.Fatal(e)}
 plan,e:=liveOriginalPlan(meta,key,sensor);if e!=nil{t.Fatal(e)}
 at,e:=localCatalogTypes(ctx,a,true);if e!=nil{t.Fatal(e)}
 bt,e:=localCatalogTypes(ctx,b,true);if e!=nil{t.Fatal(e)}
 writer:=&LocalPGWriter{conn:a,types:at,relational:true}
 verifier:=&LocalPGVerifier{conn:b,types:bt,relational:true}
 if _,e=writer.commitLiveRelational(ctx,ready,key,sensor,2,4096);!liveRetentionBlocked(e){t.Fatal("original did not hit admission fence",e)}
 for i:=0;i<2;i++{if n,ok,e:=writer.commitMixedOriginal(ctx,ready,key,sensor);e!=nil||!ok||n!=2{t.Fatal("mixed commit/replay",n,ok,e)}}
 var ordinals string
 if e=a.QueryRow(ctx,"SELECT string_agg(record_ordinal::text,',' ORDER BY record_ordinal) FROM pathfinder.sensor_identity_snapshot WHERE batch_id=$1::text::uuid",plan.BatchUUID).Scan(&ordinals);e!=nil||ordinals!="2,4"{t.Fatal("original ordinals",ordinals,e)}
 pin,ok,e:=readMixedPin(ctx,b,plan.BatchUUID);if e!=nil||!ok||pin.Original!=4||pin.Retained!=2||!pin.Floor.Equal(floor){t.Fatal("mixed pin",pin,ok,e)}
 if e=verifier.verifyLiveRelational(ctx,ready,key,sensor,2,4096,pin);e!=nil{t.Fatal("independent retained readback",e)}
 var originalInterval int
 if e=a.QueryRow(ctx,"SELECT expected_interval_seconds FROM pathfinder.sensor_identity_snapshot WHERE batch_id=$1::text::uuid AND record_ordinal=2",plan.BatchUUID).Scan(&originalInterval);e!=nil{t.Fatal(e)}
 if _,e=a.Exec(ctx,"UPDATE pathfinder.sensor_identity_snapshot SET expected_interval_seconds=999 WHERE batch_id=$1::text::uuid AND record_ordinal=2",plan.BatchUUID);e!=nil{t.Fatal(e)}
 if e=verifier.verifyLiveRelational(ctx,ready,key,sensor,2,4096,pin);e==nil||!strings.Contains(e.Error(),"mismatch"){t.Fatal("tampered retained row accepted",e)}
 if _,e=a.Exec(ctx,"UPDATE pathfinder.sensor_identity_snapshot SET expected_interval_seconds=$2 WHERE batch_id=$1::text::uuid AND record_ordinal=2",plan.BatchUUID,originalInterval);e!=nil{t.Fatal(e)}
 // The isolated direct-table proof is published only after independent
 // readback of the restored original using the exact durable pin.
 if e=verifier.verifyLiveRelational(ctx,ready,key,sensor,2,4096,pin);e!=nil{t.Fatal(e)}
 disposition,e:=sensoringest.NewMixedDisposition(meta,pin.Floor,pin.Retained,pin.Original-pin.Retained,pin.Digest);if e!=nil{t.Fatal(e)}
 if e=sensoringest.PublishMixedProof(proof,key,meta,disposition);e!=nil{t.Fatal(e)}
 if n,e:=store.ReapVerified(proof);e!=nil||n!=1{t.Fatal("receiver reclamation",n,e)}
 if d,ok,e:=sensoringest.ReadMixedDisposition(ready,key,meta);e!=nil||!ok||d.RetainedRecords!=2||d.ExpiredRecords!=2{t.Fatal("mixed retirement",d,ok,e)}
 if _,e=os.Stat(filepath.Join(ready,key+".ndjson"));!os.IsNotExist(e){t.Fatal("original not reclaimed",e)}
 originalCount:=int64(pin.Original)
 canonical:=retention.BatchPin{SensorKey:sensor.SensorID,Stream:sensoringest.Identity,WireBatchID:desc.BatchID,SchemaVersion:desc.SchemaVersion,PayloadSHA256:digest,PayloadBytes:int64(len(raw)),RecordCount:2,IndexedRecords:2,MixedFloor:&pin.Floor,OriginalRecords:&originalCount,OrdinalDigest:&pin.Digest}
 if ok,e:=retention.VerifyRetiredBatch(ready,canonical);e!=nil||!ok{t.Fatal("maintenance mixed coverage",ok,e)}
 canonical.OrdinalDigest=nil
 if ok,e:=retention.VerifyRetiredBatch(ready,canonical);e==nil||ok{t.Fatal("incomplete mixed metadata accepted",ok,e)}
}
