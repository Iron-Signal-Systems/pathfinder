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
)

// The CI-only fixture uses an explicitly simulated B receipt. Never run
// this test against C220 or a deployed database.
func TestExpirePostgres(t *testing.T){
 dsn:=os.Getenv("PF_RETENTION_FIXTURE_DSN")
 if dsn==""{t.Skip("disposable PostgreSQL fixture not configured")}
 ctx,cancel:=context.WithTimeout(context.Background(),90*time.Second);defer cancel()
 conn,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)}
 defer conn.Close(context.Background())
 var fixture bool
 if e=conn.QueryRow(ctx,"SELECT current_database()='pathfinder_c1_clone' AND (SELECT count(*) FROM pathfinder.sensor)=1 AND EXISTS(SELECT 1 FROM pathfinder.sensor WHERE sensor_key='retention-test') AND (SELECT count(*) FROM pathfinder.sensor_observation)=3").Scan(&fixture);e!=nil||!fixture{t.Fatalf("disposable fixture required: %v",e)}
 ready:=t.TempDir();if e=os.Chmod(ready,0750);e!=nil{t.Fatal(e)}
 if e=os.Mkdir(filepath.Join(ready,sensoringest.RetiredDirectory),0750);e!=nil{t.Fatal(e)}
 p,e:=Parse([]byte(approved));if e!=nil{t.Fatal(e)}
 spaces:=map[string]Tier{"pg_default":Fast,"pf_retention_fixture_warm":Warm,"pf_retention_fixture_cold":Cold}
 day:=time.Date(2026,12,6,0,0,0,0,time.UTC)
 now:=day.AddDate(0,0,91)
 req:=ExpireRequest{Family:"observations",Start:day,End:day.AddDate(0,0,1)}
 fail:=func(want string){
  t.Helper()
  if e=expireAt(ctx,conn,ready,p,spaces,req,100,now);e==nil||!strings.Contains(e.Error(),want){t.Fatalf("expected %s: %v",want,e)}
 }
 fail("retire migration rollback")
 // This fixture has already passed exact cutover equality; discard only
 // its private rollback tables, explicitly and without CASCADE.
 if _,e=conn.Exec(ctx,`DROP TABLE pathfinder_retention_previous.sensor_dns_question,
 pathfinder_retention_previous.sensor_dns_record,pathfinder_retention_previous.sensor_enrichment_name RESTRICT;
 DROP TABLE pathfinder_retention_previous.sensor_observation RESTRICT;
 DROP SCHEMA pathfinder_retention_previous RESTRICT`);e!=nil{t.Fatal(e)}
 fail("older observation cohort")
 empty:=ExpireRequest{Family:"observations",Start:day.AddDate(0,0,-1),End:day}
 if e=expireAt(ctx,conn,ready,p,spaces,empty,100,now);e!=nil{t.Fatal(e)}
 fail("cohort batch verification incomplete")
 receipt:=sensoringest.ReadyReceipt{Format:sensoringest.ReadyFormat,CustodyReceipt:sensoringest.CustodyReceipt{
 SensorID:"retention-test",Stream:sensoringest.Observations,BatchID:"retention-test-001",SHA256:strings.Repeat("a",64),RecordCount:2},
 SchemaVersion:"6",PayloadBytes:123,PreservedAt:day,FirstObservedAt:day,LastObservedAt:day.Add(time.Second)}
 key,e:=sensoringest.ReadyKey(receipt.SensorID,receipt.Stream,receipt.BatchID);if e!=nil{t.Fatal(e)}
 raw,e:=json.Marshal(receipt);if e!=nil{t.Fatal(e)}
 if e=os.WriteFile(filepath.Join(ready,sensoringest.RetiredDirectory,key+".receipt.json"),raw,0440);e!=nil{t.Fatal(e)}
 p.ColdExpirationEnabled=false;fail("expiration disabled");p.ColdExpirationEnabled=true
 now=day.AddDate(0,0,90);fail("not reached expiration")
 now=day.AddDate(0,0,91)
 // Coverage removal is a fixture-only simulation of pending projection.
 if _,e=conn.Exec(ctx,"CREATE TEMP TABLE saved_coverage AS SELECT * FROM pathfinder_correlation.batch_coverage; DELETE FROM pathfinder_correlation.batch_coverage");e!=nil{t.Fatal(e)}
 fail("correlation coverage incomplete")
 if _,e=conn.Exec(ctx,"INSERT INTO pathfinder_correlation.batch_coverage SELECT * FROM saved_coverage");e!=nil{t.Fatal(e)}
 // Exercise the scheduler's actual dispatch, first report-only and then
 // explicitly activated. Other families are tested independently.
 c,e:=p.At(now);if e!=nil{t.Fatal(e)}
 inv:=Inventory{Candidates:[]Candidate{{Family:req.Family,Start:req.Start,End:req.End,Tier:Cold,PlacementOK:true}}}
 settings:=MaintenanceSettings{Policy:p,BatchLimit:100}
 var report MaintenanceReport
 if e=runScheduledExpirations(ctx,conn,ready,settings,spaces,c,inv,&report,now);e!=nil||len(report.Expired)!=0{t.Fatalf("disabled scheduler: %+v %v",report,e)}
 settings.MaxExpirationsPerPass=1
 if e=runScheduledExpirations(ctx,conn,ready,settings,spaces,c,inv,&report,now);e!=nil||len(report.Expired)!=1||report.Expired[0]!=req{t.Fatalf("scheduled expiration: %+v %v",report,e)}
 var aggregateExists bool
 if e=conn.QueryRow(ctx,"SELECT to_regclass('pathfinder_correlation.hourly_relationship_20261206') IS NOT NULL").Scan(&aggregateExists);e!=nil||aggregateExists{t.Fatalf("aggregate partition retained: %v %v",aggregateExists,e)}
 var n,q,a int
 var floor time.Time
 if e=conn.QueryRow(ctx,`SELECT (SELECT count(*) FROM pathfinder.sensor_observation),
 (SELECT count(*) FROM pathfinder.sensor_dns_question),(SELECT count(*) FROM pathfinder.sensor_dns_record),
 (SELECT admitted_from FROM pathfinder.sensor_retention_floor WHERE stream='observations')`).Scan(&n,&q,&a,&floor);e!=nil{t.Fatal(e)}
 if n!=1||q!=1||a!=0||!floor.Equal(req.End){t.Fatalf("expiration outcome: %d %d %d %s",n,q,a,floor)}
 // The actual batch trigger, not a mock admission check, refuses an
 // attempted new identity below the committed floor.
 _,e=conn.Exec(ctx,`INSERT INTO pathfinder.sensor_batch SELECT (jsonb_populate_record(NULL::pathfinder.sensor_batch,to_jsonb(b)||jsonb_build_object('batch_id','00000000-0000-0000-0000-000000000021','wire_batch_id','late-expired-fixture'))).* FROM pathfinder.sensor_batch b WHERE wire_batch_id='retention-test-001'`)
 if e==nil||!strings.Contains(e.Error(),"sensor batch outside admitted retention range"){t.Fatalf("late batch not rejected: %v",e)}
}
