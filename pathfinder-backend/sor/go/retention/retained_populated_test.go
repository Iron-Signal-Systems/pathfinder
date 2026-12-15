package retention

import (
 "context"
 "os"
 "testing"
 "time"
 "github.com/jackc/pgx/v5"
)

// Run immediately after the restricted terminal lifecycle fixture. Its
// real A/B/C dispatch populated all seven families and reclaimed A.
func TestRetainedPopulatedPostgres(t *testing.T) {
 dsn:=os.Getenv("PF_A_STAGE_DSN");if dsn==""{t.Skip("disposable fixture required")}
 ctx,cancel:=context.WithTimeout(context.Background(),180*time.Second);defer cancel()
 conn,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer conn.Close(context.Background())
 if _,e=conn.Exec(ctx,"SET ROLE pf_retained_maintenance");e!=nil{t.Fatal(e)}
 spaces:=map[string]Tier{"pg_default":Fast,"pf_fixture_warm":Warm,"pf_fixture_cold":Cold}
 policy:=Policy{FastDays:7,WarmCutoffDays:14,ColdExpirationDays:90,ColdExpirationEnabled:true}
 day:=time.Date(2026,12,9,0,0,0,0,time.UTC)
 type fingerprint struct{rows int64; digest string}
 for _,family:=range []string{"observations","conntrack","identity","health","wifi","bluetooth_classic","bluetooth_le"}{
  t.Run(family,func(t *testing.T){
   snapshot:=func()map[string]fingerprint{
    t.Helper()
    // Administrator fingerprint is fixture-only. Maintenance owns C
    // partitions for DDL; do not grant it access to staged A payloads.
    if _,e:=conn.Exec(ctx,"RESET ROLE");e!=nil{t.Fatal(e)}
    out:=map[string]fingerprint{}
    for _,p:=range retainedFamilies[family]{
     leaf:=pgx.Identifier{retainedSchema,p.name+"_"+day.Format("20060102")}.Sanitize()
     var f fingerprint
     if e:=conn.QueryRow(ctx,"SELECT count(*),md5(coalesce(string_agg(to_jsonb(r)::text, E'\\n' ORDER BY to_jsonb(r)::text),'')) FROM "+leaf+" r").Scan(&f.rows,&f.digest);e!=nil{t.Fatal(p.name,e)}
     out[p.name]=f
    }
    if _,e:=conn.Exec(ctx,"SET ROLE pf_retained_maintenance");e!=nil{t.Fatal(e)}
    return out
   }
   initial:=snapshot()
   if initial[retainedFamilies[family][0].name].rows==0{t.Fatal("missing populated terminal fixture",family)}
   for _,p:=range retainedFamilies[family]{
    var owner string
    leaf:=pgx.Identifier{retainedSchema,p.name+"_"+day.Format("20060102")}.Sanitize()
    if e:=conn.QueryRow(ctx,"SELECT pg_get_userbyid(relowner) FROM pg_class WHERE oid=$1::regclass",leaf).Scan(&owner);e!=nil||owner!="pf_retained_maintenance"{t.Fatal("incorrect fixture leaf authority",p.name,owner,e)}
   }
   for _,step:=range []struct{tier Tier;days int}{{Warm,8},{Cold,15}}{
    moved,e:=moveRetainedDayAt(ctx,conn,policy,spaces,family,day,step.tier,day.AddDate(0,0,step.days));if e!=nil||!moved{t.Fatal(step,moved,e)}
    for name,f:=range snapshot(){if f!=initial[name]{t.Fatal("evidence changed",step,name,f,initial[name])}}
   }
   expired,e:=expireRetainedDayAt(ctx,conn,policy,spaces,family,day,day.AddDate(0,0,91));if e!=nil||!expired{t.Fatal(expired,e)}
   for _,p:=range retainedFamilies[family]{
    var absent bool
    if e:=conn.QueryRow(ctx,"SELECT to_regclass($1) IS NULL",pgx.Identifier{retainedSchema,p.name+"_"+day.Format("20060102")}.Sanitize()).Scan(&absent);e!=nil||!absent{t.Fatal(p.name,absent,e)}
   }
   if _,e=ProvisionRetainedDay(ctx,conn,spaces,family,day);e!=errRetainedDayExpired{t.Fatal("expired populated cohort recreated",e)}
  })
 }
}
