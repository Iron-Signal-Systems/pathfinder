package retention

import(
 "context"
 "os"
 "testing"
 "time"
 "github.com/jackc/pgx/v5"
)
func TestRetainedSchedulePostgres(t *testing.T){
 dsn:=os.Getenv("PF_A_STAGE_DSN");if dsn==""{t.Skip("disposable fixture required")}
 ctx,cancel:=context.WithTimeout(context.Background(),90*time.Second);defer cancel()
 conn,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer conn.Close(context.Background())
 if _,e=conn.Exec(ctx,"SET ROLE pf_retained_maintenance");e!=nil{t.Fatal(e)}
 if e=checkRetainedMaintenanceRole(ctx,conn,false);e!=nil{t.Fatal(e)}
 opts:=RetainedScheduleOptions{Policy:Policy{FastDays:7,WarmCutoffDays:14,ColdExpirationDays:90,ColdExpirationEnabled:true},Spaces:map[string]Tier{"pg_default":Fast,"pf_fixture_warm":Warm,"pf_fixture_cold":Cold},AheadDays:0,MaxProvisions:1,MaxMoves:1,MaxExpirations:1,PassTimeout:time.Minute,PollInterval:time.Second}
 // Keep fixtures on days distinct from the all-family expiry test.
 day:=time.Date(2026,10,1,0,0,0,0,time.UTC)
 if made,e:=ProvisionRetainedDay(ctx,conn,opts.Spaces,"conntrack",day);e!=nil||!made{t.Fatal(made,e)}
 now:=day.AddDate(0,0,91)
 got,e:=retainedSchedulePass(ctx,conn,opts,"conntrack",now)
 if e!=nil||got.Provisioned!=1||got.Moved!=1||got.Expired!=0{t.Fatal(got,e)}
 got,e=retainedSchedulePass(ctx,conn,opts,"conntrack",now)
 if e!=nil||got.Provisioned!=0||got.Moved!=0||got.Expired!=1{t.Fatal(got,e)}
 got,e=retainedSchedulePass(ctx,conn,opts,"conntrack",now)
 if e!=nil||got.Provisioned!=0||got.Moved!=0||got.Expired!=0{t.Fatal(got,e)}
 if _,e=ProvisionRetainedDay(ctx,conn,opts.Spaces,"conntrack",day);e==nil{t.Fatal("expired scheduled cohort recreated")}
}
