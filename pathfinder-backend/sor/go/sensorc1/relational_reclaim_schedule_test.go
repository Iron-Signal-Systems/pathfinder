package sensorc1

import(
 "context"
 "errors"
 "sync"
 "testing"
 "time"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/jackc/pgx/v5/pgconn"
)
type reclaimDispatchFixture struct{}
func(*reclaimDispatchFixture)close(){}
func(*reclaimDispatchFixture)process(context.Context,string,sensoringest.ReadyReceipt)(bool,error){return false,errors.New("unexpected READY dispatch")}
func TestAdaptiveReclaimPageDistinctParallelOwnership(t *testing.T){
 ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
 pool:=newLivePool(ctx,2,4,&reclaimDispatchFixture{},func(context.Context)(liveWorker,error){return &reclaimDispatchFixture{},nil},"reclaim")
 defer pool.close()
 var mu sync.Mutex
 active,peak:=0,0
 seen:=map[string]int{}
 gate:=make(chan struct{})
 page:=[]relationalReclaimItem{{batch:"a",committed:true},{batch:"b",committed:true},{batch:"c",committed:true},{batch:"d",committed:false}}
 result,e:=dispatchReclaimPage(pool,page,func(_ liveWorker,item relationalReclaimItem)(relationalReclaimPass,error){
  mu.Lock();active++;if active>peak{peak=active};seen[item.batch]++;if active==2&&peak==2{select{case <-gate:default:close(gate)}};mu.Unlock()
  select{case <-gate:case <-ctx.Done():return relationalReclaimPass{},ctx.Err()}
  mu.Lock();active--;mu.Unlock()
  return relationalReclaimPass{Examined:1,Completed:1,Records:10},nil
 })
 if e!=nil||result.Examined!=4||result.Completed!=3||result.Deferred!=1||result.Records!=30||peak<2||len(seen)!=3||seen["a"]!=1||seen["b"]!=1||seen["c"]!=1{t.Fatal(result,peak,seen,e)}
}
func TestAdaptiveReclaimTransientClassification(t *testing.T){
 for _,e:=range []error{context.DeadlineExceeded,&pgconn.PgError{Code:"08006"},&pgconn.PgError{Code:"57P01"}}{if !reclaimTransient(e){t.Fatal(e)}}
 for _,e:=range []error{errors.New("proof mismatch"),&pgconn.PgError{Code:"23514"},&pgconn.PgError{Code:"P0001"}}{if reclaimTransient(e){t.Fatal(e)}}
}
