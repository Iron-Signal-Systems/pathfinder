package retention

import (
 "context"
 "os"
 "strings"
 "testing"
 "time"

 "github.com/jackc/pgx/v5"
)

func TestProvisionPostgres(t *testing.T){
 dsn:=os.Getenv("PF_RETENTION_FIXTURE_DSN")
 if dsn==""{t.Skip("disposable PostgreSQL fixture not configured")}
 ctx,cancel:=context.WithTimeout(context.Background(),90*time.Second);defer cancel()
 conn,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)}
 defer conn.Close(context.Background())
 var fixture bool
 if e=conn.QueryRow(ctx,"SELECT current_database()='pathfinder_c1_clone' AND (SELECT count(*) FROM pathfinder.sensor)=1 AND EXISTS(SELECT 1 FROM pathfinder.sensor WHERE sensor_key='retention-test') AND (SELECT count(*) FROM pathfinder.sensor_observation)=1").Scan(&fixture);e!=nil||!fixture{t.Fatalf("disposable fixture required: %v",e)}
 spaces:=map[string]Tier{"pg_default":Fast,"pf_retention_fixture_warm":Warm,"pf_retention_fixture_cold":Cold}
 day:=time.Date(2026,12,7,0,0,0,0,time.UTC)
 n,e:=provisionObservationsAt(ctx,conn,spaces,"pg_default",2,day);if e!=nil||n!=2{t.Fatalf("initial future provisioning: %d %v",n,e)}
 n,e=provisionObservationsAt(ctx,conn,spaces,"pg_default",2,day);if e!=nil||n!=0{t.Fatalf("idempotent provisioning: %d %v",n,e)}
 n,e=provisionObservationsAt(ctx,conn,spaces,"pg_default",0,day.AddDate(0,0,-1))
 if e==nil||!strings.Contains(e.Error(),"below observation admission floor")||n!=0{t.Fatalf("expired partition recreated: %d %v",n,e)}
 var count int
 if e=conn.QueryRow(ctx,`SELECT count(*) FROM pg_inherits i JOIN pg_class p ON p.oid=i.inhparent
 JOIN pg_class c ON c.oid=i.inhrelid WHERE p.relnamespace='pathfinder'::regnamespace
 AND p.relname IN ('sensor_observation','sensor_dns_question','sensor_dns_record','sensor_enrichment_name')
 AND c.relname ~ '_2026120[789]$'`).Scan(&count);e!=nil||count!=12{t.Fatalf("expected 12 co-located leaves, got %d: %v",count,e)}
 if _,e=conn.Exec(ctx,"DROP TABLE pathfinder.sensor_dns_question_20261209 RESTRICT");e!=nil{t.Fatal(e)}
 n,e=provisionObservationsAt(ctx,conn,spaces,"pg_default",2,day)
 if e==nil||!strings.Contains(e.Error(),"incomplete FAST observation cohort")||n!=0{t.Fatalf("partial cohort silently repaired: %d %v",n,e)}
}
