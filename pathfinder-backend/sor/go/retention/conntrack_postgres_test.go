package retention

import (
 "context"
 "os"
 "testing"
 "time"

 "github.com/jackc/pgx/v5"
)

func TestConntrackPostgres(t *testing.T){
 dsn:=os.Getenv("PF_RETENTION_FIXTURE_DSN")
 if dsn==""{t.Skip("disposable PostgreSQL fixture not configured")}
 ctx,cancel:=context.WithTimeout(context.Background(),90*time.Second);defer cancel()
 conn,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)}
 defer conn.Close(context.Background())
 var fixture bool
 if e=conn.QueryRow(ctx,"SELECT current_database()='pathfinder_c1_clone' AND (SELECT count(*) FROM pathfinder.sensor)=1 AND EXISTS(SELECT 1 FROM pathfinder.sensor WHERE sensor_key='retention-test') AND NOT EXISTS(SELECT 1 FROM pathfinder.sensor_conntrack_event)").Scan(&fixture);e!=nil||!fixture{t.Fatalf("disposable fixture required: %v",e)}
 spaces:=map[string]Tier{"pg_default":Fast,"pf_retention_fixture_warm":Warm,"pf_retention_fixture_cold":Cold}
 tx,e:=conn.Begin(ctx);if e!=nil{t.Fatal(e)}
 if _,e=tx.Exec(ctx,"SET LOCAL timezone='UTC'; SET LOCAL datestyle='ISO, YMD'");e!=nil{t.Fatal(e)}
 inv,e:=inspectPlacement(ctx,tx,spaces,2048);if e!=nil{t.Fatal(e)}
 name,nonempty,e:=conntrackDefaultStatus(ctx,tx);if e!=nil||name==""||nonempty{t.Fatal("actual empty fallback status",name,nonempty,e)}
 if got:=unclassifiedWarnings(inv.Unclassified,name,nonempty);len(got)!=0{t.Fatal("empty fallback incorrectly blocked",got)}
 if e=tx.Commit(ctx);e!=nil{t.Fatal(e)}
 var oldest,latest Candidate
 for _,g:=range inv.Candidates{
  if g.Family!="conntrack"{continue}
  if oldest.Start.IsZero()||g.Start.Before(oldest.Start){oldest=g}
  if latest.End.IsZero()||g.End.After(latest.End){latest=g}
 }
 if oldest.Start.IsZero(){t.Fatal("missing conntrack range")}
 n,e:=provisionConntrackAt(ctx,conn,spaces,"pg_default",1,latest.End)
 if e!=nil||n!=2{t.Fatalf("extend conntrack: %d %v",n,e)}
 n,e=provisionConntrackAt(ctx,conn,spaces,"pg_default",1,latest.End)
 if e!=nil||n!=0{t.Fatalf("idempotent conntrack provisioning: %d %v",n,e)}
 p,e:=Parse([]byte(approved));if e!=nil{t.Fatal(e)}
 ready:=t.TempDir()
 req:=ExpireRequest{Family:"conntrack",Start:oldest.Start,End:oldest.End}
 if e=expireAt(ctx,conn,ready,p,spaces,req,100,oldest.End.AddDate(0,0,90));e!=nil{t.Fatal(e)}
 var floor,obsFloor time.Time
 if e=conn.QueryRow(ctx,"SELECT (SELECT admitted_from FROM pathfinder.sensor_retention_floor WHERE stream='conntrack'),(SELECT admitted_from FROM pathfinder.sensor_retention_floor WHERE stream='observations')").Scan(&floor,&obsFloor);e!=nil{t.Fatal(e)}
 if !floor.Equal(oldest.End)||!obsFloor.Equal(time.Date(2026,12,7,0,0,0,0,time.UTC)){t.Fatalf("independent floors: %s %s",floor,obsFloor)}
 n,e=provisionConntrackAt(ctx,conn,spaces,"pg_default",0,oldest.Start)
 if e==nil||n!=0{t.Fatalf("expired conntrack provisioned: %d %v",n,e)}
}
