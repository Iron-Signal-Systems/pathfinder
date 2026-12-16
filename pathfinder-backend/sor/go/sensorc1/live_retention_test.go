package sensorc1

import (
 "context"
 "errors"
 "os"
 "path/filepath"
 "sync/atomic"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "fmt"
 "testing"

 "github.com/jackc/pgx/v5/pgconn"
)

func TestLiveRetentionAdmissionDeferral(t *testing.T){
 refusal:=&pgconn.PgError{Code:"23514",Message:"sensor batch outside admitted retention range"}
 for _,e:=range []error{refusal,fmt.Errorf("writer transaction: %w",refusal)}{
  if !liveRetentionBlocked(e){t.Fatalf("retention refusal not recognized: %v",e)}
 }
 for _,e:=range []error{nil,errors.New(refusal.Message),&pgconn.PgError{Code:"23514",Message:"no partition of relation found for row"},&pgconn.PgError{Code:"23503",Message:refusal.Message},&pgconn.PgError{Code:"57014",Message:"canceling statement"}}{
  if liveRetentionBlocked(e){t.Fatalf("unrelated error masked: %v",e)}
 }
}

type retentionHoldWorker struct{
 blocked string
 calls atomic.Int64
}
func(w *retentionHoldWorker)close(){}
func(w *retentionHoldWorker)process(_ context.Context,key string,_ sensoringest.ReadyReceipt)(bool,error){
 w.calls.Add(1)
 if key==w.blocked{return false,&pgconn.PgError{Code:"23514",Message:"sensor batch outside admitted retention range"}}
 return true,nil
}
func TestLiveRetentionHold(t *testing.T){
 root:=t.TempDir()
 ready,state:=filepath.Join(root,"ready"),filepath.Join(root,"state")
 if e:=os.Mkdir(ready,0750);e!=nil{t.Fatal(e)}
 if e:=os.Mkdir(state,0700);e!=nil{t.Fatal(e)}
 custody,e:=sensoringest.OpenReadyCustodyV6(ready);if e!=nil{t.Fatal(e)}
 var keys []string
 for _,id:=range []string{"late-hold","fresh-work"}{
  batch:=sensoringest.Batch{SensorID:"test",Stream:sensoringest.Identity,SchemaVersion:"1",BatchID:id,Payload:[]byte(`{"observed_at":"2026-12-05T10:45:25Z","schema_version":"1","record_type":"endpoint_identity_snapshot","endpoints":[]}`+"\n")}
  if _,e=custody.Preserve(batch);e!=nil{t.Fatal(e)}
  key,x:=sensoringest.ReadyKey(batch.SensorID,batch.Stream,batch.BatchID);if x!=nil{t.Fatal(x)}
  keys=append(keys,key)
 }
 w:=&retentionHoldWorker{blocked:keys[0]}
 parent,stop:=context.WithTimeout(context.Background(),5*time.Second);defer stop()
 ctx,cancel:=context.WithCancelCause(parent);defer cancel(context.Canceled)
 pool:=&livePool{ctx:ctx,cancel:cancel,jobs:make(chan func(liveWorker),2)}
 o:=LiveOptions{Directory:ready,StateDir:state,Side:"a",Sensor:LiveSensor{SensorID:"test",SensorUUID:"00000000-0000-0000-0000-000000000001"}}
 // Drive the same continuous dispatcher deterministically: both keys
 // fit in the bounded queue, and the test executes those jobs explicitly.
 dispatch:=&liveContinuousState{}
 scan:=func()(LiveProgress,error){
  if _,err:=scanRetainedReady(o,pool,keys,false,dispatch);err!=nil{return LiveProgress{},err}
  if len(pool.jobs)!=len(keys){t.Fatalf("expected %d queued originals, got %d",len(keys),len(pool.jobs))}
  for range keys{(<-pool.jobs)(w)}
  return dispatch.take(o.Side),context.Cause(ctx)
 }
 p,e:=scan()
 if e!=nil||p.Completed!=1||p.RetentionBlocked!=1||w.calls.Load()!=2{t.Fatalf("first pass: %+v %v calls=%d",p,e,w.calls.Load())}
 if _,e=os.Stat(filepath.Join(state,keys[0]+".retention-blocked"));e!=nil{t.Fatal(e)}
 if _,e=os.Stat(filepath.Join(state,keys[0]+".done"));!errors.Is(e,os.ErrNotExist){t.Fatal("blocked original falsely completed",e)}
 if _,e=os.Stat(filepath.Join(ready,keys[0]+".ndjson"));e!=nil{t.Fatal("original custody lost",e)}
 p,e=scan()
 if e!=nil||p.Completed!=0||p.RetentionBlocked!=1||w.calls.Load()!=2{t.Fatalf("repeated decoding: %+v %v calls=%d",p,e,w.calls.Load())}
}
