package retention

import (
 "context"
 "os"
 "testing"
 "time"

 "github.com/jackc/pgx/v5"
)

func TestWirelessMoveCandidatePostgres(t *testing.T){
 dsn:=os.Getenv("PATHFINDER_WIRELESS_TEST_DSN");if dsn==""{t.Skip("disposable PostgreSQL CI required")}
 ctx,cancel:=context.WithTimeout(context.Background(),90*time.Second);defer cancel()
 c,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer c.Close(context.Background())
 var db string;var count int64
 if e=c.QueryRow(ctx,"SELECT current_database(),(SELECT count(*) FROM pathfinder.sensor_batch)").Scan(&db,&count);e!=nil||db!="pathfinder_c1_clone"||count!=0{t.Fatal("empty disposable database required",db,count,e)}
 day:=time.Date(2030,2,1,0,0,0,0,time.UTC)
 spaces:=map[string]Tier{"pg_default":Fast,"pf_wireless_ci_warm":Warm,"pf_wireless_ci_cold":Cold}
 p:=Policy{FastDays:2,WarmCutoffDays:7,ColdExpirationEnabled:true,ColdExpirationDays:90}
 defer func(){
  cleanup,cancel:=context.WithTimeout(context.Background(),15*time.Second);defer cancel()
  for _,parent:=range wirelessParents{if _,e:=c.Exec(cleanup,"DROP TABLE IF EXISTS "+pgx.Identifier{parent.schema,parent.name+"_20300201"}.Sanitize()+" RESTRICT");e!=nil{t.Error(e)}}
 }()
 if n,e:=provisionWirelessCandidateAt(ctx,c,spaces,"pg_default",0,day);e!=nil||n!=1{t.Fatal(n,e)}
 ready:=t.TempDir()
 move:=func(target string,now time.Time)error{return moveWirelessCandidateAt(ctx,c,ready,p,spaces,day,target,100,now)}
 if e=move("pf_wireless_ci_cold",day.AddDate(0,0,4));e==nil{t.Fatal("premature cold move")}
 if e=move("pf_wireless_ci_warm",day.AddDate(0,0,4));e!=nil{t.Fatal(e)}
 if e=move("pf_wireless_ci_warm",day.AddDate(0,0,4));e!=nil{t.Fatal("replay",e)}
 if e=move("pf_wireless_ci_cold",day.AddDate(0,0,9));e!=nil{t.Fatal(e)}
 tx,e:=c.Begin(ctx);if e!=nil{t.Fatal(e)};defer tx.Rollback(context.Background())
 if e=correlationProvisionSettings(ctx,tx);e!=nil{t.Fatal(e)}
 inv,e:=wirelessProvisionInventory(ctx,tx);if e!=nil{t.Fatal(e)}
 members,tier,e:=wirelessCohort(inv,day,spaces);if e!=nil||tier!=Cold||len(members)!=4{t.Fatal(tier,len(members),e)}
 if e=tx.Commit(ctx);e!=nil{t.Fatal(e)}
 if e=move("pf_wireless_ci_warm",day.AddDate(0,0,4));e==nil{t.Fatal("backward move")}
}
