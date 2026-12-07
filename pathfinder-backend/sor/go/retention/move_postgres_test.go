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

// Disposable fixture only. The retirement receipt simulates already
// completed B verification; this is not an end-to-end B acceptance test.
func TestMovePostgres(t *testing.T){
 dsn:=os.Getenv("PF_RETENTION_FIXTURE_DSN")
 if dsn==""{t.Skip("disposable PostgreSQL fixture not configured")}
 ctx,cancel:=context.WithTimeout(context.Background(),90*time.Second);defer cancel()
 conn,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)}
 defer conn.Close(context.Background())
 ready:=t.TempDir();if e=os.Chmod(ready,0750);e!=nil{t.Fatal(e)}
 if e=os.Mkdir(filepath.Join(ready,sensoringest.RetiredDirectory),0750);e!=nil{t.Fatal(e)}
 p,e:=Parse([]byte(approved));if e!=nil{t.Fatal(e)}
 spaces:=map[string]Tier{"pg_default":Fast,"pf_retention_fixture_warm":Warm,"pf_retention_fixture_cold":Cold}
 day:=time.Date(2026,12,6,0,0,0,0,time.UTC)
 now:=day.AddDate(0,0,4).Add(12*time.Hour)
 req:=MoveRequest{Family:"observations",Start:day,End:day.AddDate(0,0,1),TargetSpace:"pf_retention_fixture_warm"}
 if e=moveAt(ctx,conn,ready,p,spaces,req,100,now);e==nil||!strings.Contains(e.Error(),"cohort batch verification incomplete"){t.Fatalf("pending move: %v",e)}
 if _,e=conn.Exec(ctx,`INSERT INTO pathfinder.sensor_batch_index_completion(batch_id,indexed_record_count,indexer_version)
 SELECT batch_id,record_count,'fixture-only' FROM pathfinder.sensor_batch WHERE wire_batch_id='retention-test-001'`);e!=nil{t.Fatal(e)}
 receipt:=sensoringest.ReadyReceipt{Format:sensoringest.ReadyFormat,CustodyReceipt:sensoringest.CustodyReceipt{
 SensorID:"retention-test",Stream:sensoringest.Observations,BatchID:"retention-test-001",SHA256:strings.Repeat("a",64),RecordCount:2},
 SchemaVersion:"6",PayloadBytes:123,PreservedAt:day,FirstObservedAt:day,LastObservedAt:day.Add(time.Second)}
 key,e:=sensoringest.ReadyKey(receipt.SensorID,receipt.Stream,receipt.BatchID);if e!=nil{t.Fatal(e)}
 raw,e:=json.Marshal(receipt);if e!=nil{t.Fatal(e)}
 if e=os.WriteFile(filepath.Join(ready,sensoringest.RetiredDirectory,key+".receipt.json"),raw,0440);e!=nil{t.Fatal(e)}
 check:=func(want Tier,at time.Time){
  c,e:=p.At(at);if e!=nil{t.Fatal(e)}
  inv,e:=Inspect(ctx,conn,ready,c,spaces,2048,100);if e!=nil{t.Fatal(e)}
  for _,g:=range inv.Candidates{if g.Family=="observations"&&g.Start.Equal(day){
   if !g.PlacementOK||g.Tier!=want||!g.Batches.Verified{t.Fatalf("placement %+v",g)}
   return
  }}
  t.Fatal("missing moved cohort")
 }
 if e=moveAt(ctx,conn,ready,p,spaces,req,100,now);e!=nil{t.Fatal(e)}
 check(Warm,now)
 if e=moveAt(ctx,conn,ready,p,spaces,req,100,now);e!=nil{t.Fatalf("idempotent move: %v",e)}
 req.TargetSpace="pf_retention_fixture_cold"
 if e=moveAt(ctx,conn,ready,p,spaces,req,100,now);e==nil{t.Fatal("premature cold movement accepted")}
 now=day.AddDate(0,0,9)
 if e=moveAt(ctx,conn,ready,p,spaces,req,100,now);e!=nil{t.Fatal(e)}
 check(Cold,now)
 var n,q,a int
 if e=conn.QueryRow(ctx,`SELECT (SELECT count(*) FROM pathfinder.sensor_observation),
 (SELECT count(*) FROM pathfinder.sensor_dns_question),(SELECT count(*) FROM pathfinder.sensor_dns_record)`).Scan(&n,&q,&a);e!=nil{t.Fatal(e)}
 if n!=2||q!=1||a!=1{t.Fatalf("unexpected post-move data: %d %d %d",n,q,a)}
}
