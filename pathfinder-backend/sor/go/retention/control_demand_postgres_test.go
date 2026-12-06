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
 if ok,e:=processControlDemand(ctx,conn,spaces);e!=nil||!ok{t.Fatal("control provision",ok,e)}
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
