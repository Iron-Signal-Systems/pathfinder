package retention
import(
 "context"
 "os"
 "testing"
 "time"
 "github.com/jackc/pgx/v5"
)
func TestRetainedDictionaryGCPostgres(t *testing.T){
 dsn:=os.Getenv("PF_A_STAGE_DSN");if dsn==""{t.Skip("disposable fixture required")}
 ctx,cancel:=context.WithTimeout(context.Background(),60*time.Second);defer cancel()
 conn,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer conn.Close(context.Background())
 if _,e=conn.Exec(ctx,"SET ROLE pf_retained_maintenance");e!=nil{t.Fatal(e)}
 if e=checkRetainedMaintenanceRole(ctx,conn,false);e!=nil{t.Fatal(e)}
 // Run after the native A/B/C fixtures. Real retained V6 and Wi-Fi
 // facts must survive the complete sweep; add one distinct unused
 // typed fact per dictionary to simulate an expired final reference.
 for _,family:=range []string{"observations","wifi","bluetooth_classic","bluetooth_le"}{
  t.Run(family,func(t *testing.T){
   spec:=retainedDictionaries[family]
   fact:=pgx.Identifier{retainedSchema,spec.fact}.Sanitize()
   refs:=pgx.Identifier{retainedSchema,spec.reference}.Sanitize()
   // All four tuple types begin with a sensor_id UUID. Create an
   // isolated typed dictionary tuple and hash its actual binary form.
   typ:=pgx.Identifier{retainedSchema,spec.fact+"_tuple"}.Sanitize()
   if family!="observations"{typ=pgx.Identifier{retainedSchema,spec.fact[:len(spec.fact)-5]+"_tuple"}.Sanitize()}
   var before int64
   if e=conn.QueryRow(ctx,"SELECT count(*) FROM "+fact).Scan(&before);e!=nil{t.Fatal(e)}
   var key []byte
   q:="WITH x AS (SELECT jsonb_populate_record(NULL::"+typ+",'{\"sensor_id\":\"ffffffff-ffff-ffff-ffff-ffffffffffff\"}'::jsonb) AS v) INSERT INTO "+fact+"(fact_key,fact) SELECT sha256(record_send(v)),v FROM x RETURNING fact_key"
   if e=conn.QueryRow(ctx,q).Scan(&key);e!=nil{t.Fatal(e)}
   var removed,examined int64;done:=false
   for pass:=0;pass<100;pass++{
    result,e:=ReclaimRetainedDictionary(ctx,conn,family,1);if e!=nil{t.Fatal(e)}
    if result.Examined>1{t.Fatal(result)}
    removed+=result.Removed;examined+=result.Examined
    if result.SweepComplete{done=true;break}
   }
   if !done||removed!=1||examined!=before+1{t.Fatal(done,removed,examined,before)}
   var after int64;var missing bool
   if e=conn.QueryRow(ctx,"SELECT count(*) FROM "+fact).Scan(&after);e!=nil||after!=before{t.Fatal(after,before,e)}
   if e=conn.QueryRow(ctx,"SELECT EXISTS(SELECT 1 FROM "+refs+" r LEFT JOIN "+fact+" f USING(fact_key) WHERE f.fact_key IS NULL) OR EXISTS(SELECT 1 FROM "+fact+" WHERE fact_key=$1)",key).Scan(&missing);e!=nil||missing{t.Fatal(missing,e)}
  })
 }
}
