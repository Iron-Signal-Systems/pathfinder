//go:build linux || freebsd || darwin

package sender

import(
 "context"
 "path/filepath"
 "testing"
 "time"
)
func TestIncrementalSchedulerWakesOnStage(t *testing.T){
 p,err:=OpenPool(filepath.Join(t.TempDir(),"pool"),1<<20);if err!=nil{t.Fatal(err)};defer p.Close()
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 events:=make(chan DeliveryEvent,2);done:=make(chan error,1)
 go func(){done<-p.RunDelivery(ctx,DeliveryConfig{Workers:1,PollInterval:time.Hour,RetryBackoff:time.Second,TransferTimeout:time.Second,Report:func(e DeliveryEvent){events<-e}},deliveryFunc(func(_ context.Context,d Descriptor,_ []byte)(Receipt,error){return successReceipt(d),nil}))}()
 deadline:=time.Now().Add(2*time.Second)
 for{
  p.mu.Lock();started:=p.delivering;p.mu.Unlock()
  if started{break}
  if time.Now().After(deadline){t.Fatal("scheduler startup")}
  time.Sleep(time.Millisecond)
 }
 d,b,err:=Seal("Gateway","observations","5","new",[]byte("{}\n"));if err!=nil{t.Fatal(err)}
 if _,err=p.Stage(d,b);err!=nil{t.Fatal(err)}
 select{case e:=<-events:if e.Err!=nil||e.Descriptor!=d{t.Fatal(e)};case <-time.After(2*time.Second):t.Fatal("stage did not wake scheduler")}
 cancel();if err=<-done;err!=nil{t.Fatal(err)}
}
func TestReadyQueueRetryAndReplacement(t *testing.T){
 q:=newReadyQueues();now:=time.Now()
 makeHeader:=func(key string,at time.Time)pendingHeader{return pendingHeader{key:key,staged:at,d:Descriptor{Stream:"observations"}}}
 a,b:=makeHeader("a",now.Add(-time.Minute)),makeHeader("b",now)
 q.put(a,now.Add(time.Second));q.put(b,now)
 if h,ok:=q.take("observations",now);!ok||h.key!="b"{t.Fatal(h,ok)}
 if _,ok:=q.take("observations",now);ok{t.Fatal("retry admitted early")}
 q.put(a,now);q.put(a,now)
 if len(q.items)!=1{t.Fatal("duplicate queue membership")}
 if h,ok:=q.take("observations",now);!ok||h.key!="a"{t.Fatal(h,ok)}
 if len(q.items)!=0{t.Fatal("stale ready item")}
}
