package sensorreceiver

import (
 "testing"
 "context"
 "time"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/hostcpu"
)

func TestReceiverAdaptiveAdmission(t *testing.T){
 a,err:=newBatchAdmission(1,8);if err!=nil{t.Fatal(err)}
 if !a.acquire()||a.acquire(){t.Fatal("initial limit")}
 now:=time.Unix(1000,0)
 low:=hostcpu.Sample{Known:true,Busy:25}
 high:=hostcpu.Sample{Known:true,Busy:95}
 a.sample(now,high,time.Second)
 if a.acquire(){t.Fatal("over-admission")}
 a.sample(now.Add(time.Second),high,time.Second)
 if a.limit!=1{t.Fatal("grew without headroom")}
 if a.acquire(){t.Fatal("over-admission")}
 a.sample(now.Add(2*time.Second),low,time.Second)
 if a.acquire(){t.Fatal("over-admission")}
 a.sample(now.Add(3*time.Second),low,time.Second)
 if a.limit!=2||!a.acquire()||a.acquire(){t.Fatal("growth/capacity",a.limit)}
 a.release();a.release()
 // Clear pending denial sample before starting the idle interval.
 a.sample(now.Add(4*time.Second),low,time.Second)
 a.sample(now.Add(5*time.Second),low,time.Second)
 a.sample(now.Add(35*time.Second),low,time.Second)
 if a.limit!=1||a.busy!=0{t.Fatal("idle retirement",a.limit,a.busy)}
}
func TestReceiverAdaptiveBounds(t *testing.T){
 for _,p:=range [][2]int{{0,8},{1,9},{3,2}}{if _,err:=newBatchAdmission(p[0],p[1]);err==nil{t.Fatal(p)}}
 a,err:=newBatchAdmission(8,8);if err!=nil{t.Fatal(err)}
 for i:=0;i<8;i++{if !a.acquire(){t.Fatal(i)}}
 if a.acquire(){t.Fatal("fixed cap exceeded")}
}

func TestBulkAdmissionSharesSlotsAndWakes(t *testing.T){
 a,err:=newBatchAdmission(1,2);if err!=nil{t.Fatal(err)}
 if !a.acquire(){t.Fatal("legacy admission")}
 ctx,cancel:=context.WithTimeout(context.Background(),time.Second);defer cancel()
 got:=make(chan error,1)
 go func(){got<-a.AcquireBulkMember(ctx)}()
 deadline:=time.Now().Add(time.Second)
 for {
  a.mu.Lock();waiting:=a.waiting;a.mu.Unlock()
  if waiting==1{break}
  if time.Now().After(deadline){t.Fatal("waiter not registered")}
  time.Sleep(time.Millisecond)
 }
 if a.acquire(){t.Fatal("legacy bypassed shared cap")}
 now:=time.Now()
 low:=hostcpu.Sample{Known:true,Busy:20}
 a.sample(now,low,time.Second)
 a.sample(now.Add(time.Second),low,time.Second)
 if err:=<-got;err!=nil{t.Fatal(err)}
 if a.acquire(){t.Fatal("bulk bypassed shared cap")}
 stopped,stop:=context.WithCancel(context.Background());stop()
 if err:=a.AcquireBulkMember(stopped);err!=context.Canceled{t.Fatal(err)}
 a.ReleaseBulkMember(123)
 a.release()
 a.mu.Lock();defer a.mu.Unlock()
 if a.busy!=0||a.waiting!=0||a.bytes!=123{t.Fatal("accounting leak",a.busy,a.waiting,a.bytes)}
}
