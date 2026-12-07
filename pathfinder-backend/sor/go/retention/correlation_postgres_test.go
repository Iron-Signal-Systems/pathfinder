package retention

import (
 "context"
 "encoding/json"
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/jackc/pgx/v5"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
)

// Disposable CI only, after the native mover fixture has committed A
// completion. The receipt simulates independent B completion.
func TestCorrelatePostgres(t *testing.T){
 dsn:=os.Getenv("PF_RETENTION_FIXTURE_DSN")
 if dsn==""{t.Skip("disposable PostgreSQL fixture not configured")}
 ctx,cancel:=context.WithTimeout(context.Background(),90*time.Second);defer cancel()
 conn,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)}
 defer conn.Close(context.Background())
 var fixture bool
 if e=conn.QueryRow(ctx,"SELECT current_database()='pathfinder_c1_clone' AND (SELECT count(*) FROM pathfinder.sensor)=1 AND EXISTS(SELECT 1 FROM pathfinder.sensor WHERE sensor_key='retention-test') AND (SELECT count(*) FROM pathfinder.sensor_observation)=2").Scan(&fixture);e!=nil||!fixture{t.Fatalf("disposable fixture required: %v",e)}
 ready:=t.TempDir();if e=os.Chmod(ready,0750);e!=nil{t.Fatal(e)}
 if e=os.Mkdir(filepath.Join(ready,sensoringest.RetiredDirectory),0750);e!=nil{t.Fatal(e)}
 id:="00000000-0000-0000-0000-000000000012"
 run:=func()(CorrelationReport,error){return CorrelateBatch(ctx,conn,ready,id)}
 if _,e=run();e==nil||!strings.Contains(e.Error(),"retirement incomplete"){t.Fatalf("unverified source: %v",e)}
 day:=time.Date(2026,12,6,0,0,0,0,time.UTC)
 r:=sensoringest.ReadyReceipt{Format:sensoringest.ReadyFormat,CustodyReceipt:sensoringest.CustodyReceipt{
 SensorID:"retention-test",Stream:sensoringest.Observations,BatchID:"retention-test-001",SHA256:strings.Repeat("a",64),RecordCount:2},
 SchemaVersion:"6",PayloadBytes:123,PreservedAt:day,FirstObservedAt:day,LastObservedAt:day.Add(time.Second)}
 key,e:=sensoringest.ReadyKey(r.SensorID,r.Stream,r.BatchID);if e!=nil{t.Fatal(e)}
 raw,e:=json.Marshal(r);if e!=nil{t.Fatal(e)}
 if e=os.WriteFile(filepath.Join(ready,sensoringest.RetiredDirectory,key+".receipt.json"),raw,0440);e!=nil{t.Fatal(e)}
 if _,e=conn.Exec(ctx,"UPDATE pathfinder.sensor_observation SET tls_client_hello_observed=true,tls_sni='Retention.Invalid.',dns_message_type='response'");e!=nil{t.Fatal(e)}
 // Missing correlation partition must not leave a completed reservation.
 if _,e=run();e==nil{t.Fatal("missing partition accepted")}
 var n int
 if e=conn.QueryRow(ctx,"SELECT count(*) FROM pathfinder_correlation.batch_coverage").Scan(&n);e!=nil||n!=0{t.Fatalf("failed publication committed coverage %d: %v",n,e)}
 spaces:=map[string]Tier{"pg_default":Fast,"pf_retention_fixture_warm":Warm,"pf_retention_fixture_cold":Cold}
 created,e:=ProvisionCorrelationDay(ctx,conn,spaces,day)
 if e!=nil||!created{t.Fatalf("correlation provisioning %v: %v",created,e)}
 // Hold a live observation transaction while replaying an existing
 // aggregate day. The old exclusive floor lookup timed out after 2s.
 active,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer active.Close(context.Background())
 held,e:=active.Begin(ctx);if e!=nil{t.Fatal(e)};defer held.Rollback(context.Background())
 if _,e=held.Exec(ctx,"SELECT pg_advisory_xact_lock_shared($1)",sensorsor.ObservationMaintenanceLock);e!=nil{t.Fatal(e)}
 if _,e=held.Exec(ctx,"SELECT stream FROM pathfinder.sensor_retention_floor WHERE stream='observations' FOR SHARE");e!=nil{t.Fatal(e)}
 created,e=ProvisionCorrelationDay(ctx,conn,spaces,day)
 if e!=nil||created{t.Fatalf("correlation provisioning replay with active writer %v: %v",created,e)}
 if e=held.Commit(ctx);e!=nil{t.Fatal(e)}
 created,e=ProvisionCorrelationDay(ctx,conn,spaces,day.AddDate(0,0,20))
 if e==nil||created{t.Fatalf("unbacked correlation day accepted %v: %v",created,e)}
 out,completed,e:=ProcessCorrelation(ctx,conn,ready,spaces,100,16);if e!=nil||completed!=1||out.Records!=2||out.Keys!=2||out.Sightings!=3{t.Fatalf("scheduled publication %+v batches=%d: %v",out,completed,e)}
 out,e=run();if e!=nil||!out.AlreadyComplete||out.Sightings!=3{t.Fatalf("replay %+v: %v",out,e)}
 var sightings int
 if e=conn.QueryRow(ctx,"SELECT count(*),sum(sightings) FROM pathfinder_correlation.hourly_relationship").Scan(&n,&sightings);e!=nil||n!=2||sightings!=3{t.Fatalf("duplicate aggregate %d %d: %v",n,sightings,e)}
 // Restore disposable source fields so remaining lifecycle fixtures
 // continue to exercise their original independent source expectations.
 if _,e=conn.Exec(ctx,"UPDATE pathfinder.sensor_observation SET tls_client_hello_observed=false,tls_sni=NULL,dns_message_type=NULL");e!=nil{t.Fatal(e)}
}
