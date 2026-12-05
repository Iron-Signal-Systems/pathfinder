//go:build linux || freebsd || darwin

package sender

import (
 "bytes"
 "context"
 "errors"
 "os"
 "path/filepath"
 "sync"
 "testing"
 "time"
)

type deliveryFunc func(context.Context,Descriptor,[]byte)(Receipt,error)
func(f deliveryFunc)Deliver(c context.Context,d Descriptor,b []byte)(Receipt,error){return f(c,d,b)}
func successReceipt(d Descriptor)Receipt{return Receipt{SensorID:d.SensorID,Stream:d.Stream,BatchID:d.BatchID,SHA256:d.PayloadSHA256,RecordCount:d.RecordCount}}
func TestDeliverySchedulerPeerProgressAndReplay(t *testing.T){
 p,err:=OpenPool(filepath.Join(t.TempDir(),"pool"),8<<20);if err!=nil{t.Fatal(err)};defer p.Close()
 a,ab,err:=Seal("Gateway","observations","5","a",bytes.Repeat([]byte("{}\n"),100));if err!=nil{t.Fatal(err)}
 h,hb,err:=Seal("Gateway","health","2","h",[]byte("{}\n"));if err!=nil{t.Fatal(err)}
 for _,v:=range []struct{d Descriptor;b []byte}{{a,ab},{h,hb}}{if _,err=p.Stage(v.d,v.b);err!=nil{t.Fatal(err)}}
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 events:=make(chan DeliveryEvent,8)
 var mu sync.Mutex
 attempts:=0
 f:=deliveryFunc(func(_ context.Context,d Descriptor,b []byte)(Receipt,error){
  if d==a{
   if !bytes.Equal(b,ab){return Receipt{},errors.New("changed retry bytes")}
   mu.Lock();attempts++;n:=attempts;mu.Unlock()
   if n==1{return Receipt{},errors.New("simulated lost ACK")}
   r:=successReceipt(d);r.AlreadyPreserved=true;return r,nil
  }
  if d!=h||!bytes.Equal(b,hb){return Receipt{},errors.New("unexpected artifact")}
  return successReceipt(d),nil
 })
 done:=make(chan error,1)
 go func(){done<-p.RunDelivery(ctx,DeliveryConfig{Workers:1,PollInterval:5*time.Millisecond,RetryBackoff:100*time.Millisecond,TransferTimeout:time.Second,Report:func(e DeliveryEvent){events<-e}},f)}()
 timer:=time.NewTimer(5*time.Second);defer timer.Stop()
 failed,healthy,replayed:=false,false,false
 for !replayed{
  select{
  case e:=<-events:
   if e.Descriptor==a&&e.Err!=nil{failed=true}
   if e.Descriptor==h&&e.Err==nil{healthy=true}
   if e.Descriptor==a&&e.Err==nil{replayed=true;if !failed||!healthy||!e.Receipt.AlreadyPreserved{t.Fatal("peer blocked or retry invalid",failed,healthy,e)}}
  case <-timer.C:t.Fatal("delivery timed out")
  }
 }
 cancel();if err=<-done;err!=nil{t.Fatal(err)}
 if q,err:=p.Pending();err!=nil||len(q)!=0{t.Fatal(q,err)}
}
func TestSchedulerWorkerBoundAndDrain(t *testing.T){
 p,err:=OpenPool(filepath.Join(t.TempDir(),"pool"),8<<20);if err!=nil{t.Fatal(err)};defer p.Close()
 for _,id:=range []string{"one","two","three","four"}{
  d,b,err:=Seal("Gateway","observations","5",id,[]byte("{}\n"));if err!=nil{t.Fatal(err)}
  if _,err=p.Stage(d,b);err!=nil{t.Fatal(err)}
 }
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 started:=make(chan Descriptor,4);release:=make(chan struct{})
 defer func(){select{case <-release:default:close(release)}}()
 f:=deliveryFunc(func(c context.Context,d Descriptor,b []byte)(Receipt,error){
  started<-d
  select{case <-release:return successReceipt(d),nil;case <-c.Done():return Receipt{},c.Err()}
 })
 done:=make(chan error,1)
 c:=DeliveryConfig{Workers:2,PollInterval:5*time.Millisecond,RetryBackoff:time.Second,TransferTimeout:3*time.Second}
 go func(){done<-p.RunDelivery(ctx,c,f)}()
 for i:=0;i<2;i++{select{case <-started:case <-time.After(time.Second):t.Fatal("workers not started")}}
 if err=p.Close();err==nil{t.Fatal("closed active pool")}
 if err=p.RunDelivery(ctx,c,f);err==nil{t.Fatal("second scheduler admitted")}
 select{case <-started:t.Fatal("worker ceiling exceeded");case <-time.After(30*time.Millisecond):}
 cancel();close(release)
 if err=<-done;err!=nil{t.Fatal(err)}
 q,err:=p.Pending();if err!=nil||len(q)!=2{t.Fatal(q,err)}
}
func TestPendingHeaderDoesNotReadPayload(t *testing.T){
 p,err:=OpenPool(filepath.Join(t.TempDir(),"pool"),1<<20);if err!=nil{t.Fatal(err)};defer p.Close()
 d,b,err:=Seal("Gateway","observations","5","corrupt",[]byte("{}\n"));if err!=nil{t.Fatal(err)}
 if _,err=p.Stage(d,b);err!=nil{t.Fatal(err)}
 path:=p.path(batchKey(d),".batch")
 f,err:=os.OpenFile(path,os.O_RDWR,0);if err!=nil{t.Fatal(err)}
 st,err:=f.Stat();if err!=nil{f.Close();t.Fatal(err)}
 if _,err=f.WriteAt([]byte{b[len(b)-1]^1},st.Size()-1);err!=nil{f.Close();t.Fatal(err)}
 f.Close()
 h,err:=p.pendingHeaders();if err!=nil||len(h)!=1{t.Fatal(h,err)}
 if _,err=p.Load(d);err==nil{t.Fatal("corrupted payload admitted")}
}
