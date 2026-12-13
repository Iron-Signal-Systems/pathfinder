package sensorc1

import(
 "context"
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
)

type continuousTestWorker struct{
 entered chan string
 release chan struct{}
 slow string
}
func(w *continuousTestWorker)close(){}
func(w *continuousTestWorker)process(ctx context.Context,key string,r sensoringest.ReadyReceipt)(bool,error){
 w.entered<-key
 if key==w.slow{
  select{case <-w.release:case <-ctx.Done():return false,ctx.Err()}
 }
 return true,nil
}

func TestRetainedContinuousDiscoveryDoesNotDrainOrDuplicate(t *testing.T){
 dir:=filepath.Join(t.TempDir(),"ready")
 if e:=os.Mkdir(dir,0750);e!=nil{t.Fatal(e)}
 if e:=os.Chmod(dir,0750);e!=nil{t.Fatal(e)}
 store,e:=sensoringest.OpenReadyCustodyV6(dir);if e!=nil{t.Fatal(e)}
 observation:=v5.New()
 observation.SensorID=sensorID
 observation.ObservedAt=time.Unix(1796390400,123456789).UTC()
 observation.Observed.Network.Protocol="tcp"
 raw,e:=v6.Encode(observation);if e!=nil{t.Fatal(e)}
 preserve:=func(id string)string{
  batch:=sensoringest.Batch{SensorID:sensorID,Stream:sensoringest.Observations,SchemaVersion:"6",BatchID:id,Payload:append(append([]byte{},raw...),'\n')}
  if _,e:=store.Preserve(batch);e!=nil{t.Fatal(e)}
  k,e:=sensoringest.ReadyKey(sensorID,batch.Stream,id);if e!=nil{t.Fatal(e)}
  return k
 }
 first:=preserve("continuous-slow")
 stateDir:=t.TempDir()
 if e=os.Chmod(stateDir,0700);e!=nil{t.Fatal(e)}
 o:=LiveOptions{Side:"a",Directory:dir,StateDir:stateDir,Relational:true,Sensor:LiveSensor{SensorID:sensorID,SensorUUID:sensorUUID}}
 ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
 pctx,stop:=context.WithCancelCause(ctx);defer stop(context.Canceled)
 pool:=&livePool{ctx:pctx,cancel:stop,jobs:make(chan func(liveWorker),2)}
 state:=&liveContinuousState{}
 worker:=&continuousTestWorker{entered:make(chan string,2),release:make(chan struct{}),slow:first}
 if _,e=liveScanKeysMode(o,pool,[]string{first},false,state);e!=nil{t.Fatal(e)}
 if len(pool.jobs)!=1{t.Fatal("first job missing")}
 slowDone:=make(chan struct{})
 go func(){defer close(slowDone);(<-pool.jobs)(worker)}()
 select{case k:=<-worker.entered:if k!=first{t.Fatal(k)};case <-ctx.Done():t.Fatal("slow job did not enter")}
 second:=preserve("continuous-fast")
 if _,e=liveScanKeysMode(o,pool,[]string{first,second,second},false,state);e!=nil{t.Fatal(e)}
 if len(pool.jobs)!=1{t.Fatalf("duplicate or missing new work: %d",len(pool.jobs))}
 if _,e=liveScanKeysMode(o,pool,[]string{first,second},false,state);e!=nil{t.Fatal(e)}
 if len(pool.jobs)!=1{t.Fatal("duplicate queued across scans")}
 (<-pool.jobs)(worker)
 if k:=<-worker.entered;k!=second{t.Fatal(k)}
 if _,e=os.Stat(filepath.Join(stateDir,second+".done"));e!=nil{t.Fatal("fast job did not complete while slow job active",e)}
 if _,e=os.Stat(filepath.Join(stateDir,first+".done"));!os.IsNotExist(e){t.Fatal("slow job checkpoint published early",e)}
 close(worker.release)
 select{case <-slowDone:case <-ctx.Done():t.Fatal("slow job did not finish")}
 progress,e:=liveScanKeysMode(o,pool,nil,false,state);if e!=nil{t.Fatal(e)}
 if progress.Completed!=2||progress.Records!=2{t.Fatalf("lost async progress: %+v",progress)}
 if len(state.owners)!=0{t.Fatal("ownership not released")}
 if !state.claim(strings.Repeat("a",64)){t.Fatal("new ownership failed")}
 if state.claim(strings.Repeat("a",64)){t.Fatal("duplicate ownership accepted")}
 state.release(strings.Repeat("a",64))
}

func TestRetainedContinuousQueueGrowthWithoutCompletions(t *testing.T){
 var f retainedQueueFeedback
 now:=time.Unix(1000,0)
 check:=func(ms,workers,busy,pending int,headroom,want bool){
  t.Helper();grow,retire:=f.observe(now.Add(time.Duration(ms)*time.Millisecond),workers,busy,pending,headroom)
  if grow!=want||retire{t.Fatalf("at %d: grow=%t retire=%t want=%t",ms,grow,retire,want)}
 }
 check(0,4,4,6,true,false)
 check(999,4,4,6,true,false)
 check(1000,4,4,6,true,true)
 check(1100,5,5,6,true,false)
 check(2000,5,5,6,true,true)
 check(2100,6,6,6,false,false)
 check(3000,6,6,6,true,false)
 check(4000,6,6,6,true,true)
 check(4100,6,1,2,true,false)
 check(5000,6,6,6,true,false)
 check(6000,6,6,6,true,true)
}

func TestRetainedContinuousNativeCandidateGate(t *testing.T){
 dir:=filepath.Join(t.TempDir(),"ready")
 if e:=os.Mkdir(dir,0750);e!=nil{t.Fatal(e)}
 if e:=os.Chmod(dir,0750);e!=nil{t.Fatal(e)}
 store,e:=sensoringest.OpenReadyCustodyV6(dir);if e!=nil{t.Fatal(e)}
 observation:=v5.New()
 observation.SensorID=sensorID
 observation.ObservedAt=time.Unix(1796390400,123456789).UTC()
 observation.Observed.Network.Protocol="tcp"
 raw,e:=v6.Encode(observation);if e!=nil{t.Fatal(e)}
 batch:=sensoringest.Batch{SensorID:sensorID,Stream:sensoringest.Observations,SchemaVersion:"6",BatchID:"native-eligible-gate",Payload:append(raw,'\n')}
 if _,e=store.Preserve(batch);e!=nil{t.Fatal(e)}
 key,e:=sensoringest.ReadyKey(sensorID,batch.Stream,batch.BatchID);if e!=nil{t.Fatal(e)}
 broot:=filepath.Join(t.TempDir(),"b")
 if e=os.Mkdir(broot,0750);e!=nil{t.Fatal(e)}
 if e=os.Chmod(broot,0750);e!=nil{t.Fatal(e)}
 o:=LiveOptions{Side:"b",Directory:dir,StateDir:t.TempDir(),Relational:true,Sensor:LiveSensor{SensorID:sensorID,SensorUUID:sensorUUID}}
 opts:=relationalDispatchOptions{BRoot:broot}
 check:=func(want bool){t.Helper();got,e:=nativeCandidateEligible(o,opts,key);if e!=nil||got!=want{t.Fatal(got,want,e)}}
 check(true)
 o.Side="c";check(false)
 meta,e:=sensoringest.ReadReadyReceipt(dir,key);if e!=nil{t.Fatal(e)}
 if e=sensoringest.PublishCorrelationVerificationProof(broot,key,meta);e!=nil{t.Fatal(e)}
 check(true)
 marker,e:=liveMarker(o,meta);if e!=nil{t.Fatal(e)}
 if e=livePublish(filepath.Join(o.StateDir,key+".done"),marker);e!=nil{t.Fatal(e)}
 check(false)
 // A corrupt checkpoint must fail, rather than suppress work.
 if e=os.WriteFile(filepath.Join(o.StateDir,key+".done"),[]byte(strings.Repeat("0",64)+"\n"),0600);e!=nil{t.Fatal(e)}
 if _,e=nativeCandidateEligible(o,opts,key);e==nil{t.Fatal("corrupt checkpoint accepted")}
}
