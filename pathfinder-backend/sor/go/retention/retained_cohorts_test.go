package retention

import(
 "context"
 "os"
 "testing"
 "time"
 "github.com/jackc/pgx/v5"
)
func TestRetainedCohortsPostgres(t *testing.T){
 dsn:=os.Getenv("PF_A_STAGE_DSN");if dsn==""{t.Skip("disposable fixture required")}
 ctx,cancel:=context.WithTimeout(context.Background(),120*time.Second);defer cancel()
 conn,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer conn.Close(context.Background())
 if _,e=conn.Exec(ctx,"SET ROLE pf_retained_maintenance");e!=nil{t.Fatal(e)}
 if e=checkRetainedMaintenanceRole(ctx,conn,false);e!=nil{t.Fatal(e)}
 spaces:=map[string]Tier{"pg_default":Fast,"pf_fixture_warm":Warm,"pf_fixture_cold":Cold}
 p:=Policy{FastDays:7,WarmCutoffDays:14,ColdExpirationDays:90,ColdExpirationEnabled:true}
 day:=time.Date(2026,11,1,0,0,0,0,time.UTC)
 for _,family:=range []string{"observations","conntrack","identity","health","wifi","bluetooth_classic","bluetooth_le"}{
  t.Run(family,func(t *testing.T){
   created,e:=ProvisionRetainedDay(ctx,conn,spaces,family,day);if e!=nil||!created{t.Fatal(created,e)}
   created,e=ProvisionRetainedDay(ctx,conn,spaces,family,day);if e!=nil||created{t.Fatal(created,e)}
   if _,e=moveRetainedDayAt(ctx,conn,p,spaces,family,day,Warm,day.AddDate(0,0,7));e==nil{t.Fatal("moved before entire day eligible")}
   moved,e:=moveRetainedDayAt(ctx,conn,p,spaces,family,day,Warm,day.AddDate(0,0,8));if e!=nil||!moved{t.Fatal(moved,e)}
   moved,e=moveRetainedDayAt(ctx,conn,p,spaces,family,day,Warm,day.AddDate(0,0,8));if e!=nil||moved{t.Fatal(moved,e)}
   moved,e=moveRetainedDayAt(ctx,conn,p,spaces,family,day,Cold,day.AddDate(0,0,15));if e!=nil||!moved{t.Fatal(moved,e)}
   if _,e=expireRetainedDayAt(ctx,conn,p,spaces,family,day,day.AddDate(0,0,90));e==nil{t.Fatal("expired before entire day eligible")}
   disabled:=p;disabled.ColdExpirationEnabled=false
   if _,e=expireRetainedDayAt(ctx,conn,disabled,spaces,family,day,day.AddDate(0,0,91));e==nil{t.Fatal("disabled expiration accepted")}
   expired,e:=expireRetainedDayAt(ctx,conn,p,spaces,family,day,day.AddDate(0,0,91));if e!=nil||!expired{t.Fatal(expired,e)}
   expired,e=expireRetainedDayAt(ctx,conn,p,spaces,family,day,day.AddDate(0,0,91));if e!=nil||expired{t.Fatal(expired,e)}
   if _,e=ProvisionRetainedDay(ctx,conn,spaces,family,day);e==nil{t.Fatal("expired day recreated")}
  })
 }
}
