package interfaces

import (
 "context"
 "errors"
 "testing"
 "time"
)

func testCaptureLink(name string,index,mtu int)CaptureLink{
 return CaptureLink{Interface:Interface{Name:name,Index:index,MTU:mtu,AdminUp:true},HardwareType:1,HardwareTypeKnown:true}
}
func TestCaptureSupervisorLifecycle(t *testing.T){
 ctx,cancel:=context.WithCancel(context.Background())
 defer cancel()
 a,b:=testCaptureLink("eth0",2,9216),testCaptureLink("wlan0",3,1500)
 links:=[]CaptureLink{a,b}
 events:=[]WorkerEvent{}
 s:=supervisor{config:SupervisorConfig{PollInterval:time.Second,StopTimeout:time.Second,MaxWorkers:2},inventory:func()([]CaptureLink,error){return links,nil},run:func(c context.Context,_ WorkerSpec)error{<-c.Done();return c.Err()},report:func(e WorkerEvent){events=append(events,e)},workers:map[int]*workerHandle{}}
 s.step(ctx)
 if len(s.workers)!=2{t.Fatal("initial workers")}
 keep:=s.workers[3]
 old:=s.workers[2]
 a.Interface.MTU=9000
 links=[]CaptureLink{a,b}
 s.step(ctx)
 deadline:=time.Now().Add(time.Second)
 for s.workers[2]==old&&time.Now().Before(deadline){time.Sleep(time.Millisecond);s.step(ctx)}
 if s.workers[3]!=keep||s.workers[2]==old||s.workers[2]==nil||s.workers[2].spec.MTU!=9000{t.Fatal("replacement disrupted peer")}
 links=[]CaptureLink{b}
 s.step(ctx)
 deadline=time.Now().Add(time.Second)
 for len(s.workers)!=1&&time.Now().Before(deadline){time.Sleep(time.Millisecond);s.step(ctx)}
 if len(s.workers)!=1||s.workers[3]!=keep{t.Fatal("hot unplug disrupted peer")}
 if err:=s.shutdown();err!=nil{t.Fatal(err)}
 if len(events)==0{t.Fatal("no lifecycle evidence")}
}

func TestCaptureSupervisorFailureIsolation(t *testing.T){
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 a,b:=testCaptureLink("eth0",2,9000),testCaptureLink("wlan0",3,1500)
 events:=[]WorkerEvent{}
 s:=supervisor{config:SupervisorConfig{PollInterval:time.Second,StopTimeout:time.Second,MaxWorkers:2},inventory:func()([]CaptureLink,error){return []CaptureLink{a,b},nil},run:func(c context.Context,w WorkerSpec)error{
  if w.Index==2{return errors.New("socket failed")};<-c.Done();return c.Err()
 },report:func(e WorkerEvent){events=append(events,e)},workers:map[int]*workerHandle{}}
 s.step(ctx)
 peer:=s.workers[3]
 until:=time.Now().Add(time.Second)
 seen:=false
 for !seen&&time.Now().Before(until){
  time.Sleep(time.Millisecond);s.step(ctx)
  for _,e:=range events{if e.State=="worker_failed"&&e.Worker.Index==2{seen=true}}
 }
 if !seen||s.workers[3]!=peer{t.Fatal("worker failure was not isolated")}
 s.inventory=func()([]CaptureLink,error){return nil,errors.New("inventory failed")}
 s.step(ctx)
 if s.workers[3]!=peer||events[len(events)-1].State!="inventory_unavailable"{t.Fatal("inventory failure not reported")}
 if err:=s.shutdown();err!=nil{t.Fatal(err)}
}

func TestCaptureSupervisorRetirementBlocksReplacement(t *testing.T){
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 a:=testCaptureLink("eth0",2,9000)
 b:=testCaptureLink("wlan0",3,1500)
 links:=[]CaptureLink{a}
 release:=make(chan struct{})
 events:=[]WorkerEvent{}
 s:=supervisor{config:SupervisorConfig{PollInterval:time.Second,StopTimeout:time.Second,MaxWorkers:2},inventory:func()([]CaptureLink,error){return links,nil},run:func(c context.Context,w WorkerSpec)error{
  if w.Index==2&&w.MTU==9000{<-release;return nil};<-c.Done();return c.Err()
 },report:func(e WorkerEvent){events=append(events,e)},workers:map[int]*workerHandle{}}
 s.step(ctx)
 old:=s.workers[2]
 a.Interface.MTU=9216
 links=[]CaptureLink{a,b}
 s.step(ctx)
 if s.workers[2]!=old||old.retiringAt.IsZero()||s.workers[3]==nil{close(release);t.Fatal("retirement blocked unrelated worker or duplicated old worker")}
 old.retiringAt=time.Now().Add(-2*time.Second)
 s.step(ctx)
 if !old.overdue||s.workers[2]!=old{close(release);t.Fatal("overdue worker not retained")}
 close(release)
 deadline:=time.Now().Add(time.Second)
 for s.workers[2]==old&&time.Now().Before(deadline){time.Sleep(time.Millisecond);s.step(ctx)}
 if s.workers[2]==old||s.workers[2]==nil{t.Fatal("replacement never started")}
 if err:=s.shutdown();err!=nil{t.Fatal(err)}
}

func TestCaptureSupervisorLimit(t *testing.T){
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 a,b:=testCaptureLink("eth0",2,9000),testCaptureLink("wlan0",3,1500)
 events:=[]WorkerEvent{}
 s:=supervisor{config:SupervisorConfig{PollInterval:time.Second,StopTimeout:time.Second,MaxWorkers:1},inventory:func()([]CaptureLink,error){return []CaptureLink{a,b},nil},run:func(c context.Context,_ WorkerSpec)error{<-c.Done();return c.Err()},report:func(e WorkerEvent){events=append(events,e)},workers:map[int]*workerHandle{}}
 s.step(ctx)
 if len(s.workers)!=1||events[0].State!="worker_limit"{t.Fatal("worker cap not enforced")}
 if err:=s.shutdown();err!=nil{t.Fatal(err)}
}
