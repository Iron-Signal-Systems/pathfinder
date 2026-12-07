package sensorc1

import (
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "errors"
 "os"
 "path/filepath"
 "testing"
 "time"

 "github.com/jackc/pgx/v5"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
 v7 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv7"
 protocol "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationprotocol"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
)

func TestLiveV7Postgres(t *testing.T){
 dsn:=os.Getenv("PF_RETENTION_FIXTURE_DSN");if dsn==""{t.Skip("disposable PostgreSQL fixture not configured")}
 ctx,cancel:=context.WithTimeout(context.Background(),90*time.Second);defer cancel()
 admin,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer admin.Close(context.Background())
 var fixture bool
 if e=admin.QueryRow(ctx,"SELECT current_database()='pathfinder_c1_clone' AND (SELECT count(*) FROM pathfinder.sensor)=1 AND EXISTS(SELECT 1 FROM pathfinder.sensor WHERE sensor_key='retention-test')").Scan(&fixture);e!=nil||!fixture{t.Fatal("disposable fixture required",e)}
 sensor:=LiveSensor{SensorID:"retention-test"}
 if e=admin.QueryRow(ctx,"SELECT sensor_id::text FROM pathfinder.sensor WHERE sensor_key=$1",sensor.SensorID).Scan(&sensor.SensorUUID);e!=nil{t.Fatal(e)}
 // Use dedicated fixture roles and actual runtime privilege checks.
 // The server is reached over TCP in CI, so the socket-only service
 // connection guard is tested separately; never relax that guard.
 connect:=func(role string)*pgx.Conn{
  c,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)}
  if _,e=c.Exec(ctx,"SET ROLE "+pgx.Identifier{role}.Sanitize());e!=nil{c.Close(ctx);t.Fatal(e)}
  return c
 }
 a:=connect("pf_v7_fixture_a");defer a.Close(context.Background())
 b:=connect("pf_v7_fixture_b");defer b.Close(context.Background())
 if _,e=b.Exec(ctx,"SET default_transaction_read_only=on");e!=nil{t.Fatal(e)}
 at,e:=localCatalogTypes(ctx,a,true);if e!=nil{t.Fatal(e)}
 bt,e:=localCatalogTypes(ctx,b,true);if e!=nil{t.Fatal(e)}
 writer:=&LocalPGWriter{conn:a,types:at,relational:true}
 verifier:=&LocalPGVerifier{conn:b,types:bt,relational:true,role:"pf_v7_fixture_b"}
 day:=time.Date(2026,12,7,12,0,0,0,time.UTC)
 var raw []byte
 for i:=0;i<3;i++{
  rec:=v6.Record{SchemaVersion:v6.Version,SensorID:sensor.SensorID,Kind:"other_l2",Ethernet:v5.Ethernet{EtherType:"lldp"}}
  data,e:=v7.AppendNative(nil,&rec,protocol.FrameProtocols{State:protocol.Complete,LLDP:&protocol.LLDP{State:protocol.Truncated,TLVs:[]protocol.LLDPTLV{}}},day.Add(time.Duration(i)*time.Second));if e!=nil{t.Fatal(e)}
  raw=append(raw,data...);raw=append(raw,'\n')
 }
 ready:=t.TempDir();if e=os.Chmod(ready,0750);e!=nil{t.Fatal(e)}
 proof:=filepath.Join(t.TempDir(),"proof");if e=os.Mkdir(proof,0750);e!=nil{t.Fatal(e)}
 store,e:=sensoringest.OpenReadyCustodyV7(ready);if e!=nil{t.Fatal(e)}
 if e=store.EnableSoRRetirement(proof);e!=nil{t.Fatal(e)}
 hash:=sha256.Sum256(raw);sum:=hex.EncodeToString(hash[:])
 d:=bulk.Descriptor{SensorID:sensor.SensorID,Stream:"observations",SchemaVersion:"7",BatchID:"v7-live-fixture",PayloadSHA256:sum,PayloadBytes:len(raw),RecordCount:3,Encoding:"identity",EncodedSHA256:sum,EncodedBytes:len(raw)}
 bp,e:=bulk.BuildPlan(bulk.Manifest{Members:[]bulk.Descriptor{d}},bulk.MaxWireBytes);if e!=nil{t.Fatal(e)}
 if _,e=store.PreserveBulk(ctx,bytes.NewReader(raw),bp);e!=nil{t.Fatal(e)}
 key,e:=sensoringest.ReadyKey(sensor.SensorID,sensoringest.Observations,d.BatchID);if e!=nil{t.Fatal(e)}
 meta,e:=sensoringest.ReadReadyReceipt(ready,key);if e!=nil{t.Fatal(e)}
 plan,e:=liveOriginalPlan(meta,key,sensor);if e!=nil{t.Fatal(e)}
 // Both production worker roles must defer without touching the
 // original while a request is pending or exclusive DDL is active.
 for _,c:=range []*pgx.Conn{a,b}{
  release,e:=enterLiveObservationGate(ctx,c);if e!=nil{t.Fatal("empty gate",e)}
  if e=release();e!=nil{t.Fatal(e)}
 }
 if _,e=admin.Exec(ctx,"SELECT pathfinder.request_sensor_control_cohort('2026-12-07',ARRAY['sensor_observation_stp'])");e!=nil{t.Fatal(e)}
 for _,c:=range []*pgx.Conn{a,b}{
  if release,e:=enterLiveObservationGate(ctx,c);release!=nil||!errors.Is(e,errLiveControlPending){t.Fatal("pending request not gated",e)}
 }
 la:=liveA{w:writer,o:LiveOptions{Directory:ready,Sensor:sensor,Relational:true,V7Admission:true}}
 lb:=liveB{v:verifier,o:LiveOptions{Directory:ready,Sensor:sensor,Relational:true,V7Admission:true}}
 for _,w:=range []liveWorker{&la,&lb}{
  if ok,e:=w.process(ctx,key,meta);ok||e!=errLiveControlPending{t.Fatal("live worker not deferred",ok,e)}
 }
 if _,e=admin.Exec(ctx,"DELETE FROM pathfinder.sensor_control_demand WHERE cohort_day='2026-12-07'");e!=nil{t.Fatal(e)}
 tx,e:=admin.Begin(ctx);if e!=nil{t.Fatal(e)}
 if _,e=tx.Exec(ctx,"SELECT pg_advisory_xact_lock($1)",sensorsor.ObservationMaintenanceLock);e!=nil{t.Fatal(e)}
 for _,c:=range []*pgx.Conn{a,b}{
  if release,e:=enterLiveObservationGate(ctx,c);release!=nil||!errors.Is(e,errLiveControlPending){t.Fatal("exclusive DDL not gated",e)}
 }
 if e=tx.Rollback(ctx);e!=nil{t.Fatal(e)}
 // The fixture has LLDP membership, so the first write must commit.
 for i:=0;i<2;i++{r,e:=writer.commitLiveRelational(ctx,ready,key,sensor,2,4096);if e!=nil{t.Fatal("write",i,e)};if i==0&&r.NewRecords!=3||i==1&&r.ReplayedRecords!=3{t.Fatal(r)}}
 // Real B checks all projected fields and empty child tables. The socket
 // guard is not bypassed in production; test only the SQL/readback core.
 if ok,e:=lb.process(ctx,key,meta);e!=nil||!ok{t.Fatal("verify through live gate",ok,e)}
 var n int
 if e=admin.QueryRow(ctx,"SELECT count(*) FROM pathfinder.sensor_observation_lldp d JOIN pathfinder.sensor_observation o ON d.observation_at=o.observed_at AND d.observation_id=o.observation_id WHERE o.batch_id=$1::uuid",plan.BatchUUID).Scan(&n);e!=nil||n!=3{t.Fatal(n,e)}
 if _,e=admin.Exec(ctx,"UPDATE pathfinder.sensor_observation_lldp SET state='malformed' WHERE observation_id IN (SELECT observation_id FROM pathfinder.sensor_observation WHERE batch_id=$1::uuid)",plan.BatchUUID);e!=nil{t.Fatal(e)}
 if e=verifier.verifyLiveRelational(ctx,ready,key,sensor,2,4096);e==nil{t.Fatal("tampered V7 row accepted")}
 if _,e=admin.Exec(ctx,"UPDATE pathfinder.sensor_observation_lldp SET state='truncated' WHERE observation_id IN (SELECT observation_id FROM pathfinder.sensor_observation WHERE batch_id=$1::uuid)",plan.BatchUUID);e!=nil{t.Fatal(e)}
 if e=verifier.verifyLiveRelational(ctx,ready,key,sensor,2,4096);e!=nil{t.Fatal(e)}
 if e=sensoringest.PublishVerificationProof(proof,key,meta);e!=nil{t.Fatal(e)}
 if n,e:=store.ReapVerified(proof);e!=nil||n!=1{t.Fatal("reclamation",n,e)}
 if _,e=os.Stat(filepath.Join(ready,key+".ndjson"));!os.IsNotExist(e){t.Fatal("original retained",e)}
}
