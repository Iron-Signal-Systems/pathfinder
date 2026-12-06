package engine

import(
 "context"
 "errors"
 "os"
 "sync"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/acquisition"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/budget"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/hostsample"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/pressure"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/scheduler"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/source"
)
func TestExclusiveRuntimeLock(t *testing.T){
 dir:=t.TempDir();if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 f,e:=acquireLock(dir);if e!=nil{t.Fatal(e)}
 if g,e:=acquireLock(dir);e==nil{g.Close();t.Fatal("second owner admitted")}
 if e=f.Close();e!=nil{t.Fatal(e)}
 g,e:=acquireLock(dir);if e!=nil{t.Fatal(e)};g.Close()
}
func testLoop(t *testing.T)(Config,acquisition.Runner,*scheduler.Scheduler,map[string]job){
 t.Helper()
 c:=Config{Pressure:pressure.Config{MaxWorkers:2,RecoverySamples:1,MaxAge:time.Second,CPU:pressure.Threshold{High:70,Critical:90},Memory:pressure.Threshold{High:70,Critical:90},Storage:pressure.Threshold{High:70,Critical:90}},SampleInterval:5*time.Millisecond,SampleTimeout:time.Second,ScheduleTimeout:time.Second}
 b,e:=budget.New(budget.Limits{ParentBytes:1000,StagingBytes:200,ArtifactBytes:300,PoolReserveBytes:100,CriticalPercent:90,MaxSampleAge:time.Second});if e!=nil{t.Fatal(e)}
 now:=time.Now();s,e:=scheduler.New([]scheduler.Collection{{Key:"p/a",Interval:time.Minute,Retry:time.Second,Due:now},{Key:"p/b",Interval:time.Minute,Retry:time.Second,Due:now}},2);if e!=nil{t.Fatal(e)}
 return c,acquisition.Runner{Budget:b},s,map[string]job{"p/a":{collection:source.Collection{Provider:"p",Key:"a"}},"p/b":{collection:source.Collection{Provider:"p",Key:"b"}}}
}
func sample(cpu int)hostsample.Reading{
 at:=time.Now()
 return hostsample.Reading{Storage:budget.Sample{At:at,PoolFree:1000},Parent:hostsample.Dataset{Available:900},Staging:hostsample.Dataset{Available:200},Artifacts:hostsample.Dataset{Available:300},Pressure:pressure.Sample{At:at,CPUPercent:cpu}}
}
func TestLoopIndependentRecovery(t *testing.T){
 c,r,s,jobs:=testLoop(t)
 ctx,cancel:=context.WithTimeout(context.Background(),2*time.Second);defer cancel()
 var mu sync.Mutex;calls:=map[string]int{}
 read:=func(context.Context)(hostsample.Reading,error){return sample(10),nil}
 run:=func(_ context.Context,col source.Collection,_ source.Adapter)(acquisition.Result,error){mu.Lock();calls[col.Key]++;mu.Unlock();if col.Key=="a"{return acquisition.Result{State:acquisition.Unresolved},errors.New("uncertain")};return acquisition.Result{State:acquisition.Registered},nil}
 schedule:=func(_ context.Context,col source.Collection)(acquisition.ScheduleState,error){if col.Key!="b"{t.Error("read schedule for unresolved attempt")};return acquisition.ScheduleState{NextDue:time.Now().Add(time.Hour)},nil}
 observed:=0
 report,e:=loop(ctx,c,r,s,jobs,read,run,schedule,func(v Event){if v.Collection!=""{observed++;if observed==2{cancel()}}},Report{})
 if e!=nil||report.Blocked!=1||report.Registered!=1||calls["a"]!=1||calls["b"]!=1{t.Fatal(report,e,calls)}
}
func TestLoopPressureAndShutdown(t *testing.T){
 c,r,s,jobs:=testLoop(t)
 ctx,cancel:=context.WithTimeout(context.Background(),2*time.Second);defer cancel()
 reads:=0;ran:=false
 read:=func(context.Context)(hostsample.Reading,error){reads++;if reads<3{return sample(95),nil};return sample(10),nil}
 run:=func(ctx context.Context,col source.Collection,_ source.Adapter)(acquisition.Result,error){<-ctx.Done();return acquisition.Result{State:acquisition.Failed},nil}
 schedule:=func(context.Context,source.Collection)(acquisition.ScheduleState,error){return acquisition.ScheduleState{NextDue:time.Now().Add(time.Hour)},nil}
 report,e:=loop(ctx,c,r,s,jobs,read,run,schedule,func(v Event){if v.Workers>0&&!ran{ran=true;go func(){time.Sleep(20*time.Millisecond);cancel()}()}},Report{})
 if e!=nil||!ran||reads<3||report.Failed<1||report.Failed>2{t.Fatal(report,e,reads,ran)}
}

func TestSharedProcessingSlot(t *testing.T){
 c,r,s,jobs:=testLoop(t)
 ctx,cancel:=context.WithTimeout(context.Background(),2*time.Second);defer cancel()
 var mu sync.Mutex;active:=0;processed:=0;acquired:=0
 read:=func(context.Context)(hostsample.Reading,error){return sample(10),nil}
 run:=func(_ context.Context,_ source.Collection,_ source.Adapter)(acquisition.Result,error){
  mu.Lock();active++;mu.Unlock();time.Sleep(12*time.Millisecond)
  mu.Lock();active--;acquired++;mu.Unlock()
  return acquisition.Result{State:acquisition.Registered},nil
 }
 schedule:=func(context.Context,source.Collection)(acquisition.ScheduleState,error){return acquisition.ScheduleState{NextDue:time.Now().Add(time.Hour)},nil}
 process:=func(context.Context,hostsample.Reading)(bool,error){
  mu.Lock();defer mu.Unlock();if active!=0{t.Error("acquisition overlapped processing")}
  processed++;if processed>=2&&acquired>=1{cancel()};return true,nil
 }
 report,e:=loop(ctx,c,r,s,jobs,read,run,schedule,nil,Report{},process)
 if e!=nil||processed<2||report.Registered<1{t.Fatal(report,processed,e)}
}
