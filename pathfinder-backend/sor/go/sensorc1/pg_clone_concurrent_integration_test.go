//go:build pathfinder_pg18_integration

package sensorc1

import (
 "context"
 "fmt"
 "os"
 "strings"
 "sync"
 "testing"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
)

// Concurrent retries use distinct work references for the same original.
// The processor independently reads original source, commits once and
// reports every exact replay without serializing independent verification.
func TestPG18ConcurrentSameSourceExactlyOneSQLCommit(t *testing.T){
 pg:=pg18RecoveryExecutor(t)
 original:=originalFor(sensoringest.Observations)
 original.Input.WireBatchID="pg18-same-source-parallel-v1"
 original.Input.BatchUUID=sensorsor.ID("frozen-import-batch-v1",
  original.Input.SensorUUID,string(original.Input.Stream),original.Input.WireBatchID)
 p,err:=Prepare(original.Input)
 if err!=nil{t.Fatal(err)}
 ram:=t.TempDir()
 if err:=os.Chmod(ram,0700);err!=nil{t.Fatal(err)}
 processor:=&SoRProcessor{
  ReadRoot:ram,SQL:pg,
  Originals:testOriginalReader{values:map[string]OriginalBatch{p.BatchUUID:original}},
 }
 bundle:=Bundle{Format:BundleFormat,Stream:p.Stream,
  Batches:[]Prepared{p},SourceBytes:p.PayloadBytes,Records:p.Evidence.Count}
 refs:=make([]BundleReference,8)
 for i:=range refs{
  refs[i],err=PublishBundle(ram,bundle)
  if err!=nil{t.Fatal(err)}
 }
 start:=make(chan struct{})
 var wg sync.WaitGroup
 results:=make(chan string,len(refs))
 failures:=make(chan error,len(refs))
 for _,ref:=range refs{
  wg.Add(1)
  go func(ref BundleReference){
   defer wg.Done()
   <-start
   ack,err:=processor.ProcessBundle(context.Background(),ref)
   if err!=nil{failures<-err;return}
   if err:=validateCommitAck(ref,[]string{p.BatchUUID},ack);err!=nil{
    failures<-err;return
   }
   results<-ack.Outcome
  }(ref)
 }
 close(start)
 wg.Wait()
 close(results);close(failures)
 for err:=range failures{t.Errorf("parallel SQL commit: %v",err)}
 committed,replayed:=0,0
 for outcome:=range results{
  if outcome=="committed"{committed++}else if outcome=="already_committed"{replayed++}else{
   t.Errorf("unrecognized outcome %s",outcome)
  }
 }
 if committed!=1||replayed!=len(refs)-1{
  t.Errorf("concurrent commit/replay count incorrect committed=%d replayed=%d",committed,replayed)
 }
 plan,err:=BuildSoRBatch(p,original)
 if err!=nil{t.Fatal(err)}
 state,err:=pg.Inspect(context.Background(),plan)
 if err!=nil||state!=SQLComplete{
  t.Fatalf("parallel source not committed: state=%s err=%v",state,err)
 }
 if err:=pg.VerifyComplete(context.Background(),plan);err!=nil{t.Fatal(err)}
 completion:=pgAdminIntegration(t,fmt.Sprintf(
  "SELECT count(*) FROM pathfinder.sensor_batch_index_completion WHERE batch_id='%s'::uuid;",p.BatchUUID))
 if strings.TrimSpace(completion)!="1"{
  t.Fatalf("concurrent retries produced %s durable SQL completion records",completion)
 }
}
