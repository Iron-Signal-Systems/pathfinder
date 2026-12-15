package retention

import(
 "context"
 "os"
 "testing"
 "time"
 "github.com/jackc/pgx/v5"
 "github.com/jackc/pgx/v5/pgconn"
)
func TestRetainedMissingPartitionClassification(t *testing.T){
 e:=&pgconn.PgError{Code:"23514",SchemaName:retainedSchema,TableName:"observation_event",Message:"no partition of relation \"observation_event\" found for row"}
 if !IsRetainedPartitionMissing(e){t.Fatal("missing partition not deferred")}
 e.Message="check constraint violated";if IsRetainedPartitionMissing(e){t.Fatal("constraint corruption deferred")}
 e.Code="PFC02";e.Message="retained observation destination not provisioned";if !IsRetainedPartitionMissing(e){t.Fatal("exact classified missing destination not deferred")}
 e.Message="C observation destination conflict";if IsRetainedPartitionMissing(e){t.Fatal("conflict deferred")}
}
func TestRetainedDemandPostgres(t *testing.T){
 dsn:=os.Getenv("PF_A_STAGE_DSN");if dsn==""{t.Skip("disposable fixture required")}
 ctx,cancel:=context.WithTimeout(context.Background(),90*time.Second);defer cancel()
 conn,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer conn.Close(context.Background())
 now:=time.Date(2026,12,9,12,0,0,0,time.UTC)
 // Use admitted original metadata and the exact pending A completion
 // inventory. The candidate does not need a separate persistent queue.
 // This fixture checks provisioning, not proof or source acceptance.
 for _,v:=range []struct{id,wire string;age int}{
 {"00000000-0000-0000-0000-000000000191","demand-expired",100},
 {"00000000-0000-0000-0000-000000000192","demand-cold",20},
 {"00000000-0000-0000-0000-000000000193","demand-warm",10},
 }{
  at:=now.AddDate(0,0,-v.age)
  if _,e=conn.Exec(ctx,`INSERT INTO pathfinder.sensor(sensor_id,sensor_key,sensor_type,display_name) VALUES('00000000-0000-0000-0000-000000000190','demand-fixture','fixture','Demand fixture') ON CONFLICT DO NOTHING`);e!=nil{t.Fatal(e)}
  if _,e=conn.Exec(ctx,`INSERT INTO pathfinder.sensor_batch(batch_id,sensor_id,stream,wire_batch_id,schema_version,payload_sha256,payload_bytes,record_count,preserved_at,custody_reference,first_observed_at,last_observed_at) VALUES($1::uuid,'00000000-0000-0000-0000-000000000190','conntrack',$2,'1',repeat('a',64),1,1,$3,'fixture',$3,$3)`,v.id,v.wire,at);e!=nil{t.Fatal(e)}
  if _,e=conn.Exec(ctx,`INSERT INTO pathfinder_a_stage.batch_completion(batch_id,receipt_proof,source_records,committed_at) VALUES($1::uuid,repeat('a',64),1,$2)`,v.id,at);e!=nil{t.Fatal(e)}
 }
 if _,e=conn.Exec(ctx,"SET ROLE pf_retained_maintenance");e!=nil{t.Fatal(e)}
 o:=RetainedScheduleOptions{Policy:Policy{FastDays:7,WarmCutoffDays:14,ColdExpirationDays:90,ColdExpirationEnabled:true},Spaces:map[string]Tier{"pg_default":Fast,"pf_fixture_warm":Warm,"pf_fixture_cold":Cold},DemandCandidates:1,DemandProvisions:1}
 cursor:=retainedDemandCursor{}
 var provisioned,deferred int
 for i:=0;i<4;i++{
  p,e:=retainedDemandPass(ctx,conn,o,&cursor,now);if e!=nil||p.Examined>1||p.Provisioned>1{t.Fatal(p,e)}
  provisioned+=p.Provisioned;deferred+=p.Deferred
 }
 if provisioned!=2||deferred!=1{t.Fatal(provisioned,deferred)}
 inv,e:=retainedInventory(ctx,conn,o.Spaces,"conntrack");if e!=nil{t.Fatal(e)}
 found:=map[string]Tier{};for _,v:=range inv{found[v.day.Format("20060102")]=v.tier}
 if found["20261119"]!=Cold||found["20261129"]!=Warm||found["20260831"]!=""{t.Fatal(found)}
 if _,e=conn.Exec(ctx,"DROP TABLE pathfinder_c_retained.sensor_conntrack_event_20261119,pathfinder_c_retained.sensor_conntrack_event_20261129");e!=nil{t.Fatal(e)}
 // Remove synthetic pending metadata so later independent fixtures
 // continue with their original expected inventory. Remove synthetic fixture leaves.
 if _,e=conn.Exec(ctx,"RESET ROLE");e!=nil{t.Fatal(e)}
 if _,e=conn.Exec(ctx,"DELETE FROM pathfinder_a_stage.batch_completion WHERE batch_id IN ('00000000-0000-0000-0000-000000000191','00000000-0000-0000-0000-000000000192','00000000-0000-0000-0000-000000000193'); DELETE FROM pathfinder.sensor_batch WHERE sensor_id='00000000-0000-0000-0000-000000000190'; DELETE FROM pathfinder.sensor WHERE sensor_id='00000000-0000-0000-0000-000000000190'");e!=nil{t.Fatal(e)}
 // Mixed age original spanning the policy boundary: eligible days must
 // become available without creating any missing expired day.
 if _,e=conn.Exec(ctx,`INSERT INTO pathfinder.sensor(sensor_id,sensor_key,sensor_type,display_name) VALUES('00000000-0000-0000-0000-000000000190','demand-fixture','fixture','Demand fixture');
 INSERT INTO pathfinder.sensor_batch(batch_id,sensor_id,stream,wire_batch_id,schema_version,payload_sha256,payload_bytes,record_count,preserved_at,custody_reference,first_observed_at,last_observed_at)
 VALUES('00000000-0000-0000-0000-000000000191','00000000-0000-0000-0000-000000000190','conntrack','demand-mixed','1',repeat('a',64),1,2,'2026-12-09T12:00:00Z','fixture','2026-09-09T12:00:00Z','2026-09-11T12:00:00Z');
 INSERT INTO pathfinder_a_stage.batch_completion(batch_id,receipt_proof,source_records,committed_at) VALUES('00000000-0000-0000-0000-000000000191',repeat('a',64),2,'2026-12-09T12:00:00Z')`);e!=nil{t.Fatal(e)}
 if _,e=conn.Exec(ctx,"SET ROLE pf_retained_maintenance");e!=nil{t.Fatal(e)}
 cursor=retainedDemandCursor{};o.DemandCandidates=8;o.DemandProvisions=2
 p,e:=retainedDemandPass(ctx,conn,o,&cursor,now);if e!=nil||p.Provisioned!=2{t.Fatal(p,e)}
 inv,e=retainedInventory(ctx,conn,o.Spaces,"conntrack");if e!=nil{t.Fatal(e)}
 found=map[string]Tier{};for _,v:=range inv{found[v.day.Format("20060102")]=v.tier}
 if found["20260909"]!=""||found["20260910"]!=Cold||found["20260911"]!=Cold{t.Fatal(found)}
 if _,e=conn.Exec(ctx,"DROP TABLE pathfinder_c_retained.sensor_conntrack_event_20260910,pathfinder_c_retained.sensor_conntrack_event_20260911; RESET ROLE");e!=nil{t.Fatal(e)}
 if _,e=conn.Exec(ctx,"DELETE FROM pathfinder_a_stage.batch_completion WHERE batch_id='00000000-0000-0000-0000-000000000191'; DELETE FROM pathfinder.sensor_batch WHERE sensor_id='00000000-0000-0000-0000-000000000190'; DELETE FROM pathfinder.sensor WHERE sensor_id='00000000-0000-0000-0000-000000000190'");e!=nil{t.Fatal(e)}

}
