package sensorc1

import(
 "context"
 "errors"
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
 store,e:=sensoringest.OpenReadyCustodyV7(dir);if e!=nil{t.Fatal(e)}
 observation:=v5.New()
 observation.SensorID=sensorID
 observation.ObservedAt=time.Unix(1796390400,123456789).UTC()
 observation.Observed.Network.Protocol="tcp"
 raw,e:=retainedFixtureV7(observation);if e!=nil{t.Fatal(e)}
 preserve:=func(id string)string{
  batch:=sensoringest.Batch{SensorID:sensorID,Stream:sensoringest.Observations,SchemaVersion:"7",BatchID:id,Payload:append(append([]byte{},raw...),'\n')}
  if _,e:=preserveRetainedObservationFixture(context.Background(),store,batch);e!=nil{t.Fatal(e)}
  k,e:=sensoringest.ReadyKey(sensorID,batch.Stream,id);if e!=nil{t.Fatal(e)}
  return k
 }
 first:=preserve("continuous-slow")
 stateDir:=t.TempDir()
 if e=os.Chmod(stateDir,0700);e!=nil{t.Fatal(e)}
 o:=LiveOptions{Side:"a",Directory:dir,StateDir:stateDir,Sensor:LiveSensor{SensorID:sensorID,SensorUUID:sensorUUID}}
 ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
 pctx,stop:=context.WithCancelCause(ctx);defer stop(context.Canceled)
 pool:=&livePool{ctx:pctx,cancel:stop,jobs:make(chan func(liveWorker),2)}
 state:=&liveContinuousState{}
 worker:=&continuousTestWorker{entered:make(chan string,2),release:make(chan struct{}),slow:first}
 if _,e=scanRetainedReady(o,pool,[]string{first},false,state);e!=nil{t.Fatal(e)}
 if len(pool.jobs)!=1{t.Fatal("first job missing")}
 slowDone:=make(chan struct{})
 go func(){defer close(slowDone);(<-pool.jobs)(worker)}()
 select{case k:=<-worker.entered:if k!=first{t.Fatal(k)};case <-ctx.Done():t.Fatal("slow job did not enter")}
 second:=preserve("continuous-fast")
 if _,e=scanRetainedReady(o,pool,[]string{first,second,second},false,state);e!=nil{t.Fatal(e)}
 if len(pool.jobs)!=1{t.Fatalf("duplicate or missing new work: %d",len(pool.jobs))}
 if _,e=scanRetainedReady(o,pool,[]string{first,second},false,state);e!=nil{t.Fatal(e)}
 if len(pool.jobs)!=1{t.Fatal("duplicate queued across scans")}
 (<-pool.jobs)(worker)
 if k:=<-worker.entered;k!=second{t.Fatal(k)}
 if _,e=os.Stat(filepath.Join(stateDir,second+".done"));e!=nil{t.Fatal("fast job did not complete while slow job active",e)}
 if _,e=os.Stat(filepath.Join(stateDir,first+".done"));!os.IsNotExist(e){t.Fatal("slow job checkpoint published early",e)}
 close(worker.release)
 select{case <-slowDone:case <-ctx.Done():t.Fatal("slow job did not finish")}
 progress,e:=scanRetainedReady(o,pool,nil,false,state);if e!=nil{t.Fatal(e)}
 if progress.Completed!=2||progress.Records!=2{t.Fatalf("lost async progress: %+v",progress)}
 if pool.records.Load()!=2||pool.units.Load()!=2{t.Fatal("incorrect cumulative pool counters")}
 again,e:=scanRetainedReady(o,pool,nil,false,state);if e!=nil{t.Fatal(e)}
 if again!=(LiveProgress{Side:o.Side}){t.Fatalf("reported async progress twice: %+v",again)}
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
 store,e:=sensoringest.OpenReadyCustodyV7(dir);if e!=nil{t.Fatal(e)}
 observation:=v5.New()
 observation.SensorID=sensorID
 observation.ObservedAt=time.Unix(1796390400,123456789).UTC()
 observation.Observed.Network.Protocol="tcp"
 raw,e:=retainedFixtureV7(observation);if e!=nil{t.Fatal(e)}
 batch:=sensoringest.Batch{SensorID:sensorID,Stream:sensoringest.Observations,SchemaVersion:"7",BatchID:"native-eligible-gate",Payload:append(raw,'\n')}
 if _,e=preserveRetainedObservationFixture(context.Background(),store,batch);e!=nil{t.Fatal(e)}
 key,e:=sensoringest.ReadyKey(sensorID,batch.Stream,batch.BatchID);if e!=nil{t.Fatal(e)}
 broot:=filepath.Join(t.TempDir(),"b")
 if e=os.Mkdir(broot,0750);e!=nil{t.Fatal(e)}
 if e=os.Chmod(broot,0750);e!=nil{t.Fatal(e)}
 o:=LiveOptions{Side:"b",Directory:dir,StateDir:t.TempDir(),Sensor:LiveSensor{SensorID:sensorID,SensorUUID:sensorUUID}}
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

// Simulate a SQL failure at the currently owned original boundary. The
// scanner must cancel without claiming completion, release the transient
// ownership, and permit a fresh process to retry the exact READY object.
type retainedFailureWorker struct{err error}
func(w retainedFailureWorker)close(){}
func(w retainedFailureWorker)process(context.Context,string,sensoringest.ReadyReceipt)(bool,error){return false,w.err}

func TestRetainedContinuousFailureReleasesOwnershipWithoutCheckpoint(t *testing.T){
 dir,stateDir:=t.TempDir(),t.TempDir()
 if e:=os.Chmod(dir,0750);e!=nil{t.Fatal(e)}
 if e:=os.Chmod(stateDir,0700);e!=nil{t.Fatal(e)}
 store,e:=sensoringest.OpenReadyCustodyV7(dir);if e!=nil{t.Fatal(e)}
 observation:=v5.New()
 observation.SensorID=sensorID
 observation.ObservedAt=time.Unix(1796390400,123456789).UTC()
 observation.Observed.Network.Protocol="tcp"
 raw,e:=retainedFixtureV7(observation);if e!=nil{t.Fatal(e)}
 ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
 batch:=sensoringest.Batch{SensorID:sensorID,Stream:sensoringest.Observations,SchemaVersion:"7",BatchID:"continuous-retry-failed-original",Payload:append(raw,'\n')}
 if _,e=preserveRetainedObservationFixture(ctx,store,batch);e!=nil{t.Fatal(e)}
 key,e:=sensoringest.ReadyKey(sensorID,batch.Stream,batch.BatchID);if e!=nil{t.Fatal(e)}
 o:=LiveOptions{Side:"a",Directory:dir,StateDir:stateDir,Sensor:LiveSensor{SensorID:sensorID,SensorUUID:sensorUUID}}
 failedCtx,failedCancel:=context.WithCancelCause(ctx);defer failedCancel(context.Canceled)
 failedPool:=&livePool{ctx:failedCtx,cancel:failedCancel,jobs:make(chan func(liveWorker),1)}
 state:=&liveContinuousState{}
 if _,e=scanRetainedReady(o,failedPool,[]string{key},false,state);e!=nil||len(failedPool.jobs)!=1{t.Fatal("failed-original admission",e)}
 injected:=errors.New("injected SQL transaction failure")
 (<-failedPool.jobs)(retainedFailureWorker{err:injected})
 if !errors.Is(context.Cause(failedCtx),injected)||state.owned(key)||failedPool.records.Load()!=0||failedPool.units.Load()!=0{t.Fatal("failure did not release ownership or recorded false completion")}
 if _,e=os.Stat(filepath.Join(stateDir,key+".done"));!os.IsNotExist(e){t.Fatal("failed transaction published completion",e)}
 if _,e=sensoringest.ReadReadyReceipt(dir,key);e!=nil{t.Fatal("failed transaction lost original custody",e)}

 // Start with empty in-memory state, no hints, and the same durable READY.
 if e=os.Remove(filepath.Join(dir,sensoringest.ReadyHintFilename));e!=nil&&!os.IsNotExist(e){t.Fatal(e)}
 retryCtx,retryCancel:=context.WithCancelCause(ctx);defer retryCancel(context.Canceled)
 retryPool:=&livePool{ctx:retryCtx,cancel:retryCancel,jobs:make(chan func(liveWorker),1)}
 retryState:=&liveContinuousState{}
 if _,e=scanRetainedReady(o,retryPool,nil,true,retryState);e!=nil||len(retryPool.jobs)!=1{t.Fatal("durable READY not rediscovered",e)}
 worker:=&continuousTestWorker{entered:make(chan string,1)}
 (<-retryPool.jobs)(worker)
 if k:=<-worker.entered;k!=key{t.Fatal("retried wrong original",k)}
 progress,e:=scanRetainedReady(o,retryPool,nil,false,retryState)
 if e!=nil||progress.Completed!=1||progress.Records!=1||retryState.owned(key){t.Fatal("retry completion",progress,e)}
 if _,e=os.Stat(filepath.Join(stateDir,key+".done"));e!=nil{t.Fatal("successful retry did not checkpoint",e)}
 if _,e=scanRetainedReady(o,retryPool,nil,true,retryState);e!=nil||len(retryPool.jobs)!=1{t.Fatal("rediscovery admission",e)}
 // A durable checkpoint prevents a re-execution even after rediscovery.
 (<-retryPool.jobs)(worker)
 if len(worker.entered)!=0||retryPool.records.Load()!=1{t.Fatal("durable checkpoint allowed duplicate processing")}
}

// Exercise the real continuous dispatcher with a one-entry queue and no
// consumer. Cancellation while submitting the second original must not
// create durable completion or strand in-memory ownership in a pending job.
func TestRetainedContinuousBoundedAdmissionCancellation(t *testing.T){
 dir,stateDir:=t.TempDir(),t.TempDir()
 if e:=os.Chmod(dir,0750);e!=nil{t.Fatal(e)}
 if e:=os.Chmod(stateDir,0700);e!=nil{t.Fatal(e)}
 store,e:=sensoringest.OpenReadyCustodyV7(dir);if e!=nil{t.Fatal(e)}
 observation:=v5.New();observation.SensorID=sensorID
 observation.ObservedAt=time.Unix(1796390400,123456789).UTC()
 observation.Observed.Network.Protocol="tcp"
 raw,e:=retainedFixtureV7(observation);if e!=nil{t.Fatal(e)}
 ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
 var keys []string
 for _,wire:=range []string{"bounded-admission-first","bounded-admission-second"}{
  batch:=sensoringest.Batch{SensorID:sensorID,Stream:sensoringest.Observations,SchemaVersion:"7",BatchID:wire,Payload:append(append([]byte{},raw...),'\n')}
  if _,e=preserveRetainedObservationFixture(ctx,store,batch);e!=nil{t.Fatal(e)}
  key,x:=sensoringest.ReadyKey(sensorID,batch.Stream,wire);if x!=nil{t.Fatal(x)}
  keys=append(keys,key)
 }
 o:=LiveOptions{Side:"a",Directory:dir,StateDir:stateDir,Sensor:LiveSensor{SensorID:sensorID,SensorUUID:sensorUUID}}
 pctx,stop:=context.WithCancelCause(ctx);defer stop(context.Canceled)
 pool:=&livePool{ctx:pctx,cancel:stop,jobs:make(chan func(liveWorker),1)}
 state:=&liveContinuousState{}
 result:=make(chan error,1)
 go func(){_,e:=scanRetainedReady(o,pool,keys,false,state);result<-e}()
 // Wait for the claimed second original rather than using a fixed sleep.
 ticker:=time.NewTicker(time.Millisecond);defer ticker.Stop()
 for !state.owned(keys[1]){
  select{
  case e:=<-result:t.Fatal("queue did not apply backpressure",e)
  case <-ctx.Done():t.Fatal("second original was never claimed")
  case <-ticker.C:
  }
 }
 if len(pool.jobs)!=1||!state.owned(keys[0]){t.Fatal("bounded queue ownership mismatch")}
 stop(context.Canceled)
 select{
 case e:=<-result:if !errors.Is(e,context.Canceled){t.Fatal("blocked dispatch did not report cancellation",e)}
 case <-ctx.Done():t.Fatal("blocked dispatch did not stop")
 }
 if state.owned(keys[1]){t.Fatal("unsubmitted ownership leaked")}
 // A canceled queued job does not call the worker or publish completion.
 worker:=&continuousTestWorker{entered:make(chan string,1)}
 (<-pool.jobs)(worker)
 if state.owned(keys[0])||len(worker.entered)!=0||pool.records.Load()!=0||pool.units.Load()!=0{t.Fatal("canceled queued job recorded work or retained ownership")}
 for _,key:=range keys{
  if _,e=os.Stat(filepath.Join(stateDir,key+".done"));!os.IsNotExist(e){t.Fatal("canceled original checkpoint",e)}
  if _,e=sensoringest.ReadReadyReceipt(dir,key);e!=nil{t.Fatal("canceled original lost custody",e)}
 }
}


// An old V6 receipt can exist in a disposable custody fixture. It must not
// reach any retained stage worker or produce a successful checkpoint.
func TestRetainedContinuousRejectsV6BeforeWorker(t *testing.T){
 dir,stateDir:=t.TempDir(),t.TempDir()
 if e:=os.Chmod(dir,0750);e!=nil{t.Fatal(e)}
 if e:=os.Chmod(stateDir,0700);e!=nil{t.Fatal(e)}
 store,e:=sensoringest.OpenReadyCustodyV6(dir);if e!=nil{t.Fatal(e)}
 observation:=v5.New();observation.SensorID=sensorID
 observation.ObservedAt=time.Unix(1796390400,123456789).UTC()
 observation.Observed.Network.Protocol="tcp"
 raw,e:=v6.Encode(observation);if e!=nil{t.Fatal(e)}
 batch:=sensoringest.Batch{SensorID:sensorID,Stream:sensoringest.Observations,SchemaVersion:"6",BatchID:"retained-v6-refusal",Payload:append(raw,'\n')}
 if _,e=store.Preserve(batch);e!=nil{t.Fatal(e)}
 key,e:=sensoringest.ReadyKey(sensorID,batch.Stream,batch.BatchID);if e!=nil{t.Fatal(e)}
 ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
 pctx,stop:=context.WithCancelCause(ctx);defer stop(context.Canceled)
 pool:=&livePool{ctx:pctx,cancel:stop,jobs:make(chan func(liveWorker),1)}
 state:=&liveContinuousState{}
 o:=LiveOptions{Side:"a",Directory:dir,StateDir:stateDir,Sensor:LiveSensor{SensorID:sensorID,SensorUUID:sensorUUID}}
 if _,e=scanRetainedReady(o,pool,[]string{key},false,state);e!=nil||len(pool.jobs)!=1{t.Fatal("discovery",e)}
 worker:=&continuousTestWorker{entered:make(chan string,1)}
 (<-pool.jobs)(worker)
 if e=context.Cause(pctx);e==nil||!strings.Contains(e.Error(),"retained observations require V7"){t.Fatal("V6 not refused",e)}
 if state.owned(key)||len(worker.entered)!=0||pool.records.Load()!=0||pool.units.Load()!=0{t.Fatal("unsupported source reached worker or reported success")}
 if _,e=os.Stat(filepath.Join(stateDir,key+".done"));!os.IsNotExist(e){t.Fatal("unsupported source received checkpoint",e)}
 if _,e=sensoringest.ReadReadyReceipt(dir,key);e!=nil{t.Fatal("rejected original lost custody",e)}
}
