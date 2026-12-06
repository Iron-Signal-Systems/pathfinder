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

func TestSnapshotsPostgres(t *testing.T){
 dsn:=os.Getenv("PF_RETENTION_FIXTURE_DSN")
 if dsn==""{t.Skip("disposable PostgreSQL fixture not configured")}
 ctx,cancel:=context.WithTimeout(context.Background(),90*time.Second);defer cancel()
 conn,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)}
 defer conn.Close(context.Background())
 var fixture bool
 if e=conn.QueryRow(ctx,"SELECT current_database()='pathfinder_c1_clone' AND (SELECT count(*) FROM pathfinder.sensor)=1 AND EXISTS(SELECT 1 FROM pathfinder.sensor WHERE sensor_key='retention-test') AND (SELECT count(*) FROM pathfinder.sensor_identity_snapshot)=2 AND (SELECT count(*) FROM pathfinder.sensor_health)=2").Scan(&fixture);e!=nil||!fixture{t.Fatalf("disposable fixture required: %v",e)}
 ready:=t.TempDir();if e=os.Chmod(ready,0750);e!=nil{t.Fatal(e)}
 if e=os.Mkdir(filepath.Join(ready,sensoringest.RetiredDirectory),0750);e!=nil{t.Fatal(e)}
 p,e:=Parse([]byte(approved));if e!=nil{t.Fatal(e)}
 day:=time.Date(2026,12,6,0,0,0,0,time.UTC)
 now:=day.AddDate(0,0,91)
 for _,item:=range []struct{family,parent,hash,schema string;children []string}{
 {"identity","sensor_identity_snapshot","b","1",[]string{"sensor_identity_endpoint"}},
 {"health","sensor_health","c","2",[]string{"sensor_health_interface","sensor_health_storage","sensor_health_lifecycle"}},
 }{
  req:=ExpireRequest{Family:item.family,Start:day,End:day.AddDate(0,0,1)}
  run:=func(limit int)(SnapshotExpiryReport,error){return expireSnapshotsAt(ctx,conn,ready,p,req,100,limit,now)}
  if _,e=run(100);e==nil||!strings.Contains(e.Error(),"verification incomplete"){t.Fatalf("%s pending accepted: %v",item.family,e)}
  if _,e=conn.Exec(ctx,"INSERT INTO pathfinder.sensor_batch_index_completion(batch_id,indexed_record_count,indexer_version) SELECT batch_id,record_count,'fixture-only' FROM pathfinder.sensor_batch WHERE wire_batch_id=$1","retention-"+item.family+"-001");e!=nil{t.Fatal(e)}
  receipt:=sensoringest.ReadyReceipt{Format:sensoringest.ReadyFormat,CustodyReceipt:sensoringest.CustodyReceipt{SensorID:"retention-test",Stream:sensoringest.Stream(item.family),BatchID:"retention-"+item.family+"-001",SHA256:strings.Repeat(item.hash,64),RecordCount:2},SchemaVersion:item.schema,PayloadBytes:100,PreservedAt:req.End,FirstObservedAt:day,LastObservedAt:req.End}
  key,e:=sensoringest.ReadyKey(receipt.SensorID,receipt.Stream,receipt.BatchID);if e!=nil{t.Fatal(e)}
  raw,e:=json.Marshal(receipt);if e!=nil{t.Fatal(e)}
  if e=os.WriteFile(filepath.Join(ready,sensoringest.RetiredDirectory,key+".receipt.json"),raw,0440);e!=nil{t.Fatal(e)}
  if _,e=run(1);e==nil||!strings.Contains(e.Error(),"total row limit"){t.Fatalf("%s partial delete allowed: %v",item.family,e)}
  report,e:=run(100);if e!=nil{t.Fatal(e)}
  if report.Parents!=1||len(report.Children)!=len(item.children){t.Fatalf("%s report %+v",item.family,report)}
  for _,table:=range append([]string{item.parent},item.children...){
   var n int
   if e=conn.QueryRow(ctx,"SELECT count(*) FROM "+pgx.Identifier{"pathfinder",table}.Sanitize()).Scan(&n);e!=nil||n!=1{t.Fatalf("%s retained count %d: %v",table,n,e)}
  }
  for _,table:=range item.children{if report.Children[table]!=1{t.Fatalf("unexpected child count: %+v",report)}}
  var floor time.Time
  if e=conn.QueryRow(ctx,"SELECT admitted_from FROM pathfinder.sensor_retention_floor WHERE stream=$1",item.family).Scan(&floor);e!=nil||!floor.Equal(req.End){t.Fatalf("%s floor %s: %v",item.family,floor,e)}
  if _,e=run(100);e==nil{t.Fatal("expired range accepted again")}
 }
}
