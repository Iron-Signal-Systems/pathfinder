package projection

import (
 "context"
 "encoding/json"
 "os"
 "strings"
 "testing"
 "time"

 "github.com/jackc/pgx/v5"
)

func TestAtomicMergeIntegration(t *testing.T){
 dsn:=os.Getenv("PATHFINDER_CORRELATION_MERGE_TEST_DSN");if dsn==""{t.Skip("disposable merge database not configured")}
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 db,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer db.Close(ctx)
 pins:=make([]json.RawMessage,4)
 for i:=range pins{
  key:=strings.Repeat(string(rune('a'+i)),64)
  p:=map[string]any{"discovery_id":i+1,"original_key":key,"stream":"observations","sensor_id":"sensor-a","wire_batch_id":key,"schema_version":"6","record_count":2,"original_bytes":100,"encoded_bytes":50,"archive_locator":key[:2]+"/"+key+"/original.ndjson.zst"}
  for _,field:=range []string{"original_sha256","receipt_sha256","manifest_sha256","encoded_sha256","membership_sha256","completion_sha256","proof_sha256"}{p[field]=strings.Repeat("f",64)}
  b,e:=json.Marshal(p);if e!=nil{t.Fatal(e)};pins[i]=b
 }
 page,e:=json.Marshal(pins);if e!=nil{t.Fatal(e)}
 if _,e=db.Exec(ctx,"SELECT correlation.stage_page(gen_random_uuid(),0,4,NULL,$1::text::jsonb)",string(page));e!=nil{t.Fatal(e)}
 at:=time.Date(2026,12,6,12,0,0,123456789,time.UTC).UnixNano()
 k:=Key{Sensor:"sensor-a",Interface:"eth0",InterfaceIndex:2,VLAN:20,Kind:SNI,Name:"example.com",IP:"192.0.2.4",Hour:utcHour(at)}
 first:=Result{Records:2,Coverage:"supported",Rows:[]Row{{Key:k,Count:2,FirstNS:at,LastNS:at+1}}}
 second:=Result{Records:2,Coverage:"supported",Rows:[]Row{{Key:k,Count:1,FirstNS:at-1,LastNS:at+5}}}
 var stageOID string
 assertStage:=func(){
  t.Helper()
  var oid string
  var count int
  if e:=db.QueryRow(ctx,"SELECT 'pg_temp.correlation_stage'::regclass::oid::text,(SELECT count(*) FROM pg_temp.correlation_stage)").Scan(&oid,&count);e!=nil||count!=0{t.Fatal("stage not empty",oid,count,e)}
  if stageOID==""{stageOID=oid}else if oid!=stageOID{t.Fatal("worker stage recreated",oid,stageOID)}
 }
 for i,r:=range []Result{first,second}{
  if changed,e:=MergeWithStageAnalysis(ctx,db,int64(i+1),pins[i],r,i==0);e!=nil||!changed{t.Fatal(changed,e)}
  assertStage()
  if changed,e:=Merge(ctx,db,int64(i+1),pins[i],r);e!=nil||changed{t.Fatal("replay",changed,e)}
 }
 conflict:=first;conflict.Rows=append([]Row(nil),first.Rows...);conflict.Rows[0].Count=1
 if _,e=Merge(ctx,db,1,pins[0],conflict);e==nil{t.Fatal("conflicting replay accepted")}
 bad:=first;bad.Rows=append(append([]Row(nil),first.Rows...),first.Rows[0])
 if _,e=Merge(ctx,db,3,pins[2],bad);e==nil{t.Fatal("duplicate contribution accepted")}
 assertStage()
 var count,lo,hi int64
 if e=db.QueryRow(ctx,"SELECT observation_count,first_ns,last_ns FROM correlation.hourly_activity").Scan(&count,&lo,&hi);e!=nil||count!=3||lo!=at-1||hi!=at+5{t.Fatal(count,lo,hi,e)}
 var projected,contrib,pending,rels int
 if e=db.QueryRow(ctx,"SELECT (SELECT count(*) FROM correlation.projected_original),(SELECT count(*) FROM correlation.original_contribution),(SELECT count(*) FROM correlation.pending_original),(SELECT count(*) FROM correlation.relationship)").Scan(&projected,&contrib,&pending,&rels);e!=nil||projected!=2||contrib!=2||pending!=2||rels!=1{t.Fatal(projected,contrib,pending,rels,e)}
 // Retry the failed original with a distinct key. No stale staged rows
 // may survive rollback or leak from the previous successful original.
 retry:=first;retry.Rows=append([]Row(nil),first.Rows...)
 // Same name/kind with different full scope and address must not alias.
 otherScope:=first.Rows[0];otherScope.VLAN=21
 otherIP:=first.Rows[0];otherIP.IP="192.0.2.5"
 retry.Rows=append(retry.Rows,otherScope,otherIP)
 if changed,e:=MergeWithStageAnalysis(ctx,db,3,pins[2],retry,false);e!=nil||!changed{t.Fatal(changed,e)}
 assertStage()
 if e=db.QueryRow(ctx,`SELECT count(*) FROM correlation.original_contribution c JOIN correlation.relationship r USING(relationship_id)
 WHERE c.discovery_id=3 AND r.sensor_id='sensor-a' AND r.interface_name='eth0' AND r.interface_index=2
 AND r.kind='sni_destination' AND r.name='example.com'
 AND (r.vlan,host(r.ip)) IN ((20,'192.0.2.4'),(21,'192.0.2.4'),(20,'192.0.2.5'))`).Scan(&contrib);e!=nil||contrib!=3{t.Fatal(contrib,e)}
 // Zero matches are covered observations, not missing evidence.
 empty:=Result{Records:2,Coverage:"supported",Rows:[]Row{}}
 if changed,e:=Merge(ctx,db,4,pins[3],empty);e!=nil||!changed{t.Fatal(changed,e)}
 if e=db.QueryRow(ctx,"SELECT count(*) FROM correlation.pending_original").Scan(&pending);e!=nil||pending!=0{t.Fatal(pending,e)}
}
