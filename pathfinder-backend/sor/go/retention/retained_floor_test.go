package retention
import("context";"os";"testing";"time";"github.com/jackc/pgx/v5")
func TestRetainedCreationFloorPostgres(t *testing.T){
 dsn:=os.Getenv("PF_A_STAGE_DSN");if dsn==""{t.Skip("disposable fixture required")}
 ctx,cancel:=context.WithTimeout(context.Background(),90*time.Second);defer cancel()
 conn,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer conn.Close(context.Background())
 now:=time.Date(2026,12,9,12,0,0,0,time.UTC);old:=now.AddDate(0,0,-100).Truncate(24*time.Hour)
 p:=Policy{FastDays:7,WarmCutoffDays:14,ColdExpirationDays:90,ColdExpirationEnabled:true}
 spaces:=map[string]Tier{"pg_default":Fast,"pf_fixture_warm":Warm,"pf_fixture_cold":Cold}
 if _,e=conn.Exec(ctx,"SET ROLE pf_retained_maintenance");e!=nil{t.Fatal(e)}
 if made,e:=ProvisionRetainedDay(ctx,conn,spaces,"conntrack",old);e!=nil||!made{t.Fatal(made,e)}
 if e=advanceRetainedCreationFloor(ctx,conn,p,now);e!=nil{t.Fatal(e)}
 if made,e:=ProvisionRetainedDay(ctx,conn,spaces,"conntrack",old);e!=nil||made{t.Fatal("existing old cohort cannot drain",made,e)}
 if _,e=ProvisionRetainedDay(ctx,conn,spaces,"conntrack",old.AddDate(0,0,-1));e!=errRetainedDayExpired{t.Fatal("old missing cohort reopened",e)}
 p.ColdExpirationDays=120
 if e=advanceRetainedCreationFloor(ctx,conn,p,now);e!=nil{t.Fatal(e)}
 var floor string
 if e=conn.QueryRow(ctx,"SELECT first_day::text FROM pathfinder_c_retained.creation_floor WHERE singleton").Scan(&floor);e!=nil||floor!="2026-09-10"{t.Fatal(floor,e)}
 // Classification is based on distinct destination days, not receipt bounds.
 if _,e=conn.Exec(ctx,"RESET ROLE; SET ROLE pf_retained_c");e!=nil{t.Fatal(e)}
 rows,e:=conn.Query(ctx,"SELECT cohort_day::text,disposition FROM pathfinder_c_retained.classify_destination_days('conntrack','sensor_conntrack_event',ARRAY[$1::date,$2::date,$3::date,$1::date])",old.Format("2006-01-02"),old.AddDate(0,0,-1).Format("2006-01-02"),now.Format("2006-01-02"));if e!=nil{t.Fatal(e)}
 got:=map[string]string{};for rows.Next(){var day,status string;if e=rows.Scan(&day,&status);e!=nil{rows.Close();t.Fatal(e)};got[day]=status};e=rows.Err();rows.Close();if e!=nil{t.Fatal(e)}
 if len(got)!=3||got[old.Format("2006-01-02")]!="retained"||got[old.AddDate(0,0,-1).Format("2006-01-02")]!="expired"||got[now.Format("2006-01-02")]!="missing"{t.Fatal(got)}
 if _,e=conn.Exec(ctx,"SELECT * FROM pathfinder_c_retained.classify_destination_days('wifi','sensor_conntrack_event',ARRAY['2026-12-09'::date])");e==nil{t.Fatal("cross-family classification accepted")}
 // Test-only metadata isolates the SQL gate from fixture proof setup.
 if _,e=conn.Exec(ctx,"RESET ROLE");e!=nil{t.Fatal(e)}
 if _,e=conn.Exec(ctx,`INSERT INTO pathfinder.sensor(sensor_id,sensor_key,sensor_type,display_name) VALUES('00000000-0000-0000-0000-000000000194','floor-fixture','fixture','Floor fixture')`);e!=nil{t.Fatal(e)}
 for i,v:=range []struct{id string;day time.Time;held bool}{
 {"00000000-0000-0000-0000-000000000195",old.Add(12*time.Hour),false},
 {"00000000-0000-0000-0000-000000000196",old.AddDate(0,0,-1).Add(12*time.Hour),true},
 }{
  if _,e=conn.Exec(ctx,`INSERT INTO pathfinder.sensor_batch(batch_id,sensor_id,stream,wire_batch_id,schema_version,payload_sha256,payload_bytes,record_count,preserved_at,custody_reference,first_observed_at,last_observed_at) VALUES($1::uuid,'00000000-0000-0000-0000-000000000194','conntrack',$2,'1',repeat('a',64),1,1,$3,'fixture',$3,$3)`,v.id,v.id,v.day);e!=nil{t.Fatal(e)}
  if _,e=conn.Exec(ctx,"SET ROLE pf_retained_c");e!=nil{t.Fatal(e)}
  _,e=conn.Exec(ctx,"SELECT pathfinder_c_retained.check_original_day($1::uuid,repeat('a',64))",v.id)
  if v.held&&!IsRetainedLateHold(e)||!v.held&&e!=nil{t.Fatal(i,v.held,e)}
  if _,e=conn.Exec(ctx,"RESET ROLE");e!=nil{t.Fatal(e)}
 }
 // Test-only teardown. Production has no rewind operation.
 if _,e=conn.Exec(ctx,"DELETE FROM pathfinder.sensor_batch WHERE sensor_id='00000000-0000-0000-0000-000000000194'; DELETE FROM pathfinder.sensor WHERE sensor_id='00000000-0000-0000-0000-000000000194'; UPDATE pathfinder_c_retained.creation_floor SET first_day='1970-01-01'; DROP TABLE pathfinder_c_retained.sensor_conntrack_event_"+old.Format("20060102"));e!=nil{t.Fatal(e)}
}
