//go:build linux || freebsd || darwin

package sender

import(
 "context"
 "errors"
 "testing"
 "time"
)
func TestCapacityWakeRegisteredAtomicallyAndBroadcast(t *testing.T){
 c,s:=pipelineFixture(t)
 w,err:=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
 defer w.Close()
 row:=[]byte("{}\n")
 for i:=0;i<2;i++{if _,err=w.Write(row);err!=nil{t.Fatal(err)}}
 var first,second <-chan struct{}
 if n,err:=w.writeRecord(row,&first);n!=0||!errors.Is(err,ErrPipelineCapacity)||first==nil{t.Fatal(n,err)}
 if n,err:=w.writeRecord(row,&second);n!=0||!errors.Is(err,ErrPipelineCapacity)||first!=second{t.Fatal(n,err)}
 if err=w.Maintain(time.Now());err!=nil{t.Fatal(err)}
 for _,ch:=range []<-chan struct{}{first,second}{select{case <-ch:default:t.Fatal("slot closure did not notify waiter")}}
 if n,err:=w.Write(row);n!=len(row)||err!=nil{t.Fatal(n,err)}
}
func TestRetryWakeDoesNotWaitForPollInterval(t *testing.T){
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 wake:=make(chan struct{})
 rejected:=make(chan struct{})
 done:=make(chan error,1)
 go func(){
  attempts:=0
  row:=[]byte("{}\n")
  n,err:=retryUnacceptedWithWake(ctx,5*time.Second,4*time.Second,row,func(b []byte)(int,error,<-chan struct{}){
   attempts++
   if attempts==1{close(rejected);return 0,ErrPipelineCapacity,wake}
   return len(b),nil,nil
  },func(e error)bool{return errors.Is(e,ErrPipelineCapacity)},func(){},func(){})
  if err==nil&&(n!=len(row)||attempts!=2){err=errors.New("unexpected acceptance")}
  done<-err
 }()
 select{case <-rejected:case <-time.After(time.Second):t.Fatal("no capacity rejection")}
 // Signal may occur before retry enters select; no lost wake.
 close(wake)
 select{case err:=<-done:if err!=nil{t.Fatal(err)};case <-time.After(time.Second):t.Fatal("retry waited for polling instead of capacity wake")}
}
