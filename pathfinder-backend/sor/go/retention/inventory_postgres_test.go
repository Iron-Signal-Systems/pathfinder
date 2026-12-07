package retention

import (
 "context"
 "os"
 "testing"
 "time"

 "github.com/jackc/pgx/v5"
)

// CI invokes this against the disposable populated PostgreSQL 18 fixture,
// after native cutover and again after physical tablespace relocation.
func TestInspectPostgres(t *testing.T){
 dsn:=os.Getenv("PF_RETENTION_FIXTURE_DSN")
 if dsn==""{t.Skip("disposable PostgreSQL fixture not configured")}
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 conn,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)}
 defer conn.Close(context.Background())
 ready:=t.TempDir();if e=os.Chmod(ready,0750);e!=nil{t.Fatal(e)}
 p,e:=Parse([]byte(approved));if e!=nil{t.Fatal(e)}
 now:=time.Date(2026,12,10,12,0,0,0,time.UTC)
 c,e:=p.At(now);if e!=nil{t.Fatal(e)}
 spaces:=map[string]Tier{"pg_default":Fast,"pf_retention_fixture_warm":Warm,"pf_retention_fixture_cold":Cold}
 got,e:=Inspect(ctx,conn,ready,c,spaces,2048,100);if e!=nil{t.Fatal(e)}
 found:=false
 for _,g:=range got.Candidates{
  if g.Family!="observations"||!g.Start.Equal(time.Date(2026,12,6,0,0,0,0,time.UTC)){continue}
  found=true
  if !g.PlacementOK||g.Tier!=Tier(os.Getenv("PF_RETENTION_EXPECT_TIER"))||len(g.Members)!=4||
   !g.BatchCheckPerformed||!g.Batches.Complete||g.Batches.Checked!=1||g.Batches.Pending!=1||g.Batches.Verified{
   t.Fatalf("unexpected fixture candidate: %+v",g)
  }
 }
 if !found{t.Fatalf("missing actual observation cohort: %+v",got)}
 for _,name:=range got.Unclassified{if name=="sensor_conntrack_event_default"{return}}
 t.Fatal("default partition not explicitly reported")
}
