package retention

import(
 "context"
 "os"
 "testing"
 "time"

 "github.com/jackc/pgx/v5"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
)

// Disposable CI fixture only. Validate runtime demand servicing and the
// protocol-child expiration operation against real PostgreSQL FK DDL.
func TestControlDemandPostgres(t *testing.T){
 dsn:=os.Getenv("PF_RETENTION_FIXTURE_DSN");if dsn==""{t.Skip("disposable PostgreSQL fixture not configured")}
 ctx,cancel:=context.WithTimeout(context.Background(),90*time.Second);defer cancel()
 conn,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer conn.Close(context.Background())
 var fixture bool
 if e=conn.QueryRow(ctx,"SELECT current_database()='pathfinder_c1_clone' AND (SELECT count(*) FROM pathfinder.sensor)=1 AND EXISTS(SELECT 1 FROM pathfinder.sensor WHERE sensor_key='retention-test')").Scan(&fixture);e!=nil||!fixture{t.Fatal("disposable fixture required",e)}
 var pending int
 if e=conn.QueryRow(ctx,"SELECT cardinality(members) FROM pathfinder.sensor_control_demand WHERE cohort_day='2026-12-07'").Scan(&pending);e!=nil||pending!=2{t.Fatal("demand merge",pending,e)}
 spaces:=map[string]Tier{"pg_default":Fast,"pf_retention_fixture_warm":Warm,"pf_retention_fixture_cold":Cold}
 // Model a running observation transaction holding the shared
 // maintenance gate and canonical floor fence. The no-op preflight
 // must not wait for that fence, and maintenance must drain it rather
 // than timing out at the previous two-second lock limit.
 active,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer active.Close(context.Background())
 held,e:=active.Begin(ctx);if e!=nil{t.Fatal(e)};defer held.Rollback(context.Background())
 if _,e=held.Exec(ctx,"SELECT pg_advisory_xact_lock_shared($1)",sensorsor.ObservationMaintenanceLock);e!=nil{t.Fatal(e)}
 if _,e=held.Exec(ctx,"SELECT admitted_from FROM pathfinder.sensor_retention_floor WHERE stream='observations' FOR SHARE");e!=nil{t.Fatal(e)}
 if ok,e:=provisionedHorizon(ctx,conn,spaces,"pg_default","observations",time.Date(2026,12,7,12,0,0,0,time.UTC),0);e!=nil||!ok{t.Fatal("no-op provisioning while writer active",ok,e)}
 type outcome struct{ok bool;err error}
 finished:=make(chan outcome,1)
 go func(){ok,e:=processControlDemand(ctx,conn,spaces);finished<-outcome{ok,e}}()
 select{
 case r:=<-finished:t.Fatal("maintenance did not wait for active observation",r)
 case <-time.After(2500*time.Millisecond):
 }
 if e=held.Commit(ctx);e!=nil{t.Fatal(e)}
 select{
 case r:=<-finished:if r.err!=nil||!r.ok{t.Fatal("control provision after drain",r)}
 case <-ctx.Done():t.Fatal(ctx.Err())
 }
 if ok,e:=processControlDemand(ctx,conn,spaces);e!=nil||ok{t.Fatal("empty demand replay",ok,e)}
 day:=time.Date(2026,12,7,0,0,0,0,time.UTC)
 tx,e:=conn.BeginTx(ctx,pgx.TxOptions{});if e!=nil{t.Fatal(e)};defer tx.Rollback(context.Background())
 if _,e=tx.Exec(ctx,"SET LOCAL timezone='UTC'");e!=nil{t.Fatal(e)}
 inv,e:=inspectPlacement(ctx,tx,spaces,maxRetentionLeaves);if e!=nil{t.Fatal(e)}
 var g *Candidate
 for i:=range inv.Candidates{v:=&inv.Candidates[i];if v.Family=="observations"&&v.Start.Equal(day){g=v}}
 if g==nil||!g.PlacementOK||g.Tier!=Fast||len(g.Members)!=11{t.Fatal("sparse cohort inventory",g)}
 control:=map[string]bool{};for _,n:=range sensorsor.CandidateControlCopyOrder{control[n]=true}
 var leaves []string
 for _,n:=range g.Members{
  var parent string
  if e=tx.QueryRow(ctx,"SELECT p.relname::text FROM pg_inherits i JOIN pg_class p ON p.oid=i.inhparent WHERE i.inhrelid=$1::text::regclass",pgx.Identifier{"pathfinder",n}.Sanitize()).Scan(&parent);e!=nil{t.Fatal(e)}
  if control[parent]{leaves=append(leaves,n)}
 }
 if len(leaves)!=7{t.Fatal("control leaf roster",leaves)}
 if e=dropControlDay(ctx,tx,day,leaves);e!=nil{t.Fatal("dependency-closed expiration",e)}
 after,e:=inspectPlacement(ctx,tx,spaces,maxRetentionLeaves);if e!=nil{t.Fatal(e)}
 for _,v:=range after.Candidates{if v.Family=="observations"&&v.Start.Equal(day)&&(!v.PlacementOK||len(v.Members)!=4){t.Fatal("base cohort damaged",v)}}
 // Keep all fixture evidence and memberships for subsequent tests.
 if e=tx.Rollback(ctx);e!=nil{t.Fatal(e)}
}
