package discovery

import (
 "context"
 "os"
 "testing"
 "time"

 "github.com/jackc/pgx/v5"
)

func TestProductiveDispatchDoesNotSleep(t *testing.T){
 ctx,cancel:=context.WithTimeout(context.Background(),time.Second);defer cancel()
 calls:=0
 e:=Run(ctx,time.Minute,func(context.Context)(int,error){
  calls++
  if calls==4{cancel();return 0,nil}
  return 1,nil
 })
 if e!=nil||calls!=4{t.Fatal(calls,e)}
}
func TestIdleWait(t *testing.T){
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Millisecond);defer cancel()
 calls:=0
 if e:=Run(ctx,time.Minute,func(context.Context)(int,error){calls++;return 0,nil});e!=nil||calls!=1{t.Fatal(calls,e)}
}

func TestDiscoveryIntegration(t *testing.T){
 s,d:=os.Getenv("PATHFINDER_CORRELATION_TEST_SOURCE"),os.Getenv("PATHFINDER_CORRELATION_TEST_TARGET")
 if s==""||d==""{t.Skip("disposable databases not configured")}
 ctx,cancel:=context.WithTimeout(context.Background(),20*time.Second);defer cancel()
 src,e:=pgx.Connect(ctx,s);if e!=nil{t.Fatal(e)};defer src.Close(ctx)
 dst,e:=pgx.Connect(ctx,d);if e!=nil{t.Fatal(e)};defer dst.Close(ctx)
 first,e:=Poll(ctx,src,dst);if e!=nil||first.Staged!=4||first.Cursor!=4{t.Fatal(first,e)}
 second,e:=Poll(ctx,src,dst);if e!=nil||second.Staged!=0||second.Cursor!=4{t.Fatal(second,e)}
 var candidates,pending int
 if e=dst.QueryRow(ctx,"SELECT (SELECT count(*) FROM correlation.original_candidate),(SELECT count(*) FROM correlation.pending_original)").Scan(&candidates,&pending);e!=nil||candidates!=4||pending!=4{t.Fatal(candidates,pending,e)}
 // A mismatched source UUID or rewind cannot silently reset local cursor.
 if _,e=dst.Exec(ctx,"SELECT correlation.stage_page(gen_random_uuid(),4,4,(SELECT last_pin FROM correlation.discovery_status),'[]'::jsonb)");e==nil{t.Fatal("catalog replacement accepted")}
 if _,e=dst.Exec(ctx,"SELECT correlation.stage_page((SELECT catalog_id FROM correlation.discovery_status),4,3,(SELECT last_pin FROM correlation.discovery_status),'[]'::jsonb)");e==nil{t.Fatal("rewind accepted")}
 if _,e=dst.Exec(ctx,"SELECT correlation.stage_page((SELECT catalog_id FROM correlation.discovery_status),4,5,(SELECT last_pin FROM correlation.discovery_status),'[]'::jsonb)");e==nil{t.Fatal("incomplete page accepted")}
 if _,e=dst.Exec(ctx,"SELECT correlation.stage_page((SELECT catalog_id FROM correlation.discovery_status),4,4,'{}'::jsonb,'[]'::jsonb)");e==nil{t.Fatal("conflicting anchor accepted")}
 if e=dst.QueryRow(ctx,"SELECT last_id FROM correlation.discovery_status").Scan(&candidates);e!=nil||candidates!=4{t.Fatal(candidates,e)}
}
