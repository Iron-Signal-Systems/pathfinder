package scheduler

import (
 "context"
 "encoding/json"
 "errors"
 "os"
 "strings"
 "sync"
 "testing"
 "time"
 "unicode/utf8"

 "github.com/jackc/pgx/v5"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/correlation/go/projection"
)

func TestRetryBounds(t *testing.T){
 for _,o:=range []string{"awaiting_retirement","retryable_error","unavailable","conflict"}{
  a,b:=retryDelay(0,o),retryDelay(1,o)
  if a<=0||b<=a||retryDelay(100000,o)>time.Hour{t.Fatal(o,a,b)}
 }
 s:=boundedError(errors.New(strings.Repeat("あ",2000)+"\x00"))
 if len(s)>4096||!utf8.ValidString(s)||strings.ContainsRune(s,0){t.Fatal("invalid error bound")}
}
func TestPersistentDispatchIntegration(t *testing.T){
 dsn:=os.Getenv("PATHFINDER_CORRELATION_SCHEDULER_TEST_DSN");if dsn==""{t.Skip("disposable scheduler database not configured")}
 ctx,cancel:=context.WithTimeout(context.Background(),15*time.Second);defer cancel()
 connect:=func()*pgx.Conn{c,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};t.Cleanup(func(){c.Close(context.Background())});return c}
 dispatch,w1,w2,observer:=connect(),connect(),connect(),connect()
 page:=make([]map[string]any,5)
 for i:=range page{
  key:=strings.Repeat(string(rune('a'+i)),64)
  p:=map[string]any{"discovery_id":i+1,"original_key":key,"stream":"observations","sensor_id":"sensor-a","wire_batch_id":key,"schema_version":"6","record_count":2,"original_bytes":100,"encoded_bytes":50,"archive_locator":key[:2]+"/"+key+"/original.ndjson.zst"}
  for _,f:=range []string{"original_sha256","receipt_sha256","manifest_sha256","encoded_sha256","membership_sha256","completion_sha256","proof_sha256"}{p[f]=strings.Repeat("f",64)}
  page[i]=p
 }
 b,e:=json.Marshal(page);if e!=nil{t.Fatal(e)}
 if _,e=observer.Exec(ctx,"SELECT correlation.stage_page(gen_random_uuid(),0,5,NULL,$1::text::jsonb)",string(b));e!=nil{t.Fatal(e)}
 run,stop:=context.WithCancel(ctx);defer stop()
 var mu sync.Mutex
 active:=map[int64]bool{};calls:=map[int64]int{};peak:=0
 firstTwo:=make(chan struct{});release:=make(chan struct{})
 project:=func(c context.Context,db *pgx.Conn,id int64,pin []byte)(bool,bool,error){
  mu.Lock()
  if active[id]{mu.Unlock();return false,false,errors.New("duplicate active original")}
  active[id]=true;calls[id]++;if len(active)>peak{peak=len(active);if peak==2{close(firstTwo)}}
  mu.Unlock()
  defer func(){mu.Lock();delete(active,id);mu.Unlock()}()
  select{case <-release:case <-c.Done():return false,false,c.Err()}
  if id==1{return false,false,nil}
  if id==2{return false,false,errors.New("fixture conflict")}
  changed,e:=projection.Merge(c,db,id,pin,projection.Result{Records:2,Coverage:"supported",Rows:[]projection.Row{}})
  return e==nil,changed,e
 }
 events:=make(chan Event,5)
 cfg:=Config{Idle:time.Minute,JobTimeout:10*time.Second,Report:func(e Event){events<-e},Classify:func(error)string{return "conflict"}}
 done:=make(chan error,1)
 go func(){done<-Run(run,dispatch,[]*pgx.Conn{w1,w2},cfg,project)}()
 select{case <-firstTwo:case <-ctx.Done():t.Fatal("workers did not overlap")}
 var locked bool
 if e=observer.QueryRow(ctx,"SELECT pg_try_advisory_lock($1)",lockKey).Scan(&locked);e!=nil||locked{t.Fatal("scheduler ownership not fenced",locked,e)}
 close(release)
 outcomes:=map[int64]string{}
 for i:=0;i<5;i++{select{case ev:=<-events:outcomes[ev.ID]=ev.Outcome;case <-ctx.Done():t.Fatal("productive queue stalled",outcomes)}}
 stop()
 if e=<-done;e!=nil{t.Fatal(e)}
 if outcomes[1]!="awaiting_retirement"||outcomes[2]!="conflict"{t.Fatal(outcomes)}
 for _,id:=range []int64{3,4,5}{if outcomes[id]!="projected"{t.Fatal(outcomes)}}
 mu.Lock();for id,n:=range calls{if n!=1{t.Errorf("duplicate attempt %d: %d",id,n)}};if peak!=2{t.Error(peak)};mu.Unlock()
 var n int
 if e=observer.QueryRow(ctx,"SELECT count(*) FROM correlation.pending_original WHERE attempts=1 AND next_attempt_at>clock_timestamp()").Scan(&n);e!=nil||n!=2{t.Fatal(n,e)}
 // PostgreSQL can observe a canceled session disconnect asynchronously.
 // Require bounded reacquisition, not instantaneous network teardown.
 deadline:=time.Now().Add(3*time.Second)
 for {
  if e=observer.QueryRow(ctx,"SELECT pg_try_advisory_lock($1)",lockKey).Scan(&locked);e!=nil{t.Fatal(e)}
  if locked{break}
  if time.Now().After(deadline){t.Fatal("scheduler lock not released within 3 seconds")}
  time.Sleep(20*time.Millisecond)
 }
 if _,e=observer.Exec(ctx,"SELECT pg_advisory_unlock($1)",lockKey);e!=nil{t.Fatal(e)}
}
