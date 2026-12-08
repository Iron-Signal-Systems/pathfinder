package retention

import (
 "context"
 "os"
 "testing"
 "time"

 "github.com/jackc/pgx/v5"
)
func TestWirelessProvisionCandidatePostgres(t *testing.T){
 dsn:=os.Getenv("PATHFINDER_WIRELESS_TEST_DSN");if dsn==""{t.Skip("disposable PostgreSQL CI required")}
 ctx,cancel:=context.WithTimeout(context.Background(),60*time.Second);defer cancel()
 c,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer c.Close(context.Background())
 var db string;var n int64
 if e=c.QueryRow(ctx,"SELECT current_database(),(SELECT count(*) FROM pathfinder.sensor_batch)").Scan(&db,&n);e!=nil||db!="pathfinder_c1_clone"||n!=0{t.Fatal("empty CI database required",db,n,e)}
 day:=time.Date(2030,1,1,0,0,0,0,time.UTC);spaces:=map[string]Tier{"pg_default":Fast}
 // This test runs in a disposable container before the whole-original
 // fixture. Clean the exact fixture leaves even on assertion failure.
 defer func(){
  cleanup,cancel:=context.WithTimeout(context.Background(),15*time.Second);defer cancel()
  for _,p:=range wirelessParents{for i:=0;i<2;i++{
   leaf:=pgx.Identifier{p.schema,p.name+"_"+day.AddDate(0,0,i).Format("20060102")}.Sanitize()
   if _,e:=c.Exec(cleanup,"DROP TABLE IF EXISTS "+leaf+" RESTRICT");e!=nil{t.Error(e)}
  }}
  if _,e:=c.Exec(cleanup,"UPDATE pathfinder.sensor_retention_floor SET admitted_from='-infinity' WHERE stream='wifi'");e!=nil{t.Error(e)}
 }()
 if n,e:=provisionWirelessCandidateAt(ctx,c,spaces,"pg_default",1,day);e!=nil||n!=2{t.Fatal(n,e)}
 if n,e:=provisionWirelessCandidateAt(ctx,c,spaces,"pg_default",1,day);e!=nil||n!=0{t.Fatal("repeated DDL",n,e)}
 var leaves int
 if e=c.QueryRow(ctx,`SELECT count(*) FROM pg_inherits WHERE inhparent IN ('pathfinder.sensor_wifi_observation'::regclass,'pathfinder.sensor_bt_classic_observation'::regclass,'pathfinder.sensor_ble_observation'::regclass,'pathfinder_correlation.wireless_hourly_relationship'::regclass)`).Scan(&leaves);e!=nil||leaves!=8{t.Fatal(leaves,e)}
 // Repair a missing member without replacing existing leaves.
 if _,e=c.Exec(ctx,"DROP TABLE pathfinder.sensor_wifi_observation_20300102");e!=nil{t.Fatal(e)}
 if n,e:=provisionWirelessCandidateAt(ctx,c,spaces,"pg_default",1,day);e!=nil||n!=1{t.Fatal("repair",n,e)}
 // Shared hourly day must never be recreated below any stream's floor.
 if _,e=c.Exec(ctx,"UPDATE pathfinder.sensor_retention_floor SET admitted_from='2030-01-02 00:00:00+00' WHERE stream='wifi'");e!=nil{t.Fatal(e)}
 if _,e=provisionWirelessCandidateAt(ctx,c,spaces,"pg_default",1,day);e==nil{t.Fatal("expired day provisioned")}
 if _,e=c.Exec(ctx,"UPDATE pathfinder.sensor_retention_floor SET admitted_from='-infinity' WHERE stream='wifi'");e!=nil{t.Fatal(e)}
 if _,e=c.Exec(ctx,"CREATE TABLE pathfinder.wireless_bad_default PARTITION OF pathfinder.sensor_ble_observation DEFAULT");e!=nil{t.Fatal(e)}
 defer c.Exec(context.Background(),"DROP TABLE IF EXISTS pathfinder.wireless_bad_default")
 if _,e=provisionWirelessCandidateAt(ctx,c,spaces,"pg_default",1,day);e==nil{t.Fatal("default partition accepted")}
}
