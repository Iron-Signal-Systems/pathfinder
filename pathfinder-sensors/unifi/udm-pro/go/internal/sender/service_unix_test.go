//go:build linux || freebsd || darwin

package sender

import(
 "context"
 "path/filepath"
 "testing"
 "time"
)
func TestServiceIndependentLoopsAndFinalStatus(t *testing.T){
 root:=t.TempDir()
 p,err:=OpenPool(filepath.Join(root,"pool"),8<<20);if err!=nil{t.Fatal(err)};defer p.Close()
 var lanes []*ReleaseSpool
 for _,stream:=range deliveryStreams{
  v:="1";if stream=="observations"{v="5"}else if stream=="health"{v="2"}
  s,err:=OpenReleaseSpool(filepath.Join(root,stream),"Gateway",stream,v,1<<20);if err!=nil{t.Fatal(err)}
  if _,err=s.Publish("batch",[]byte("{}\n"));err!=nil{t.Fatal(err)}
  lanes=append(lanes,s)
 }
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 statuses:=make(chan ServiceStatus,32)
 done:=make(chan error,1)
 cfg:=ServiceConfig{Delivery:DeliveryConfig{Workers:2,PollInterval:5*time.Millisecond,RetryBackoff:20*time.Millisecond,TransferTimeout:time.Second},
 Rollover:RolloverConfig{Interval:10*time.Millisecond,MaxReleasesPerIteration:8,MaxReceiptsPerIteration:8},HealthInterval:10*time.Millisecond,
 Emit:func(st ServiceStatus)error{select{case statuses<-st:default:};return nil}}
 go func(){done<-p.RunService(ctx,cfg,deliveryFunc(func(_ context.Context,d Descriptor,_ []byte)(Receipt,error){return successReceipt(d),nil}),lanes...)}()
 timeout:=time.NewTimer(5*time.Second);defer timeout.Stop()
 for{
  select{
  case s:=<-statuses:
   n:=uint64(0);for _,l:=range s.Lanes{n+=l.DeliverySettled}
   if n==4{cancel();goto final}
  case err:=<-done:t.Fatal("service stopped",err)
  case <-timeout.C:t.Fatal("service did not drain")
  }
 }
 final:
 if err=<-done;err!=nil{t.Fatal(err)}
 found:=false
 for len(statuses)>0{if s:=<-statuses;s.Final{found=true;if !s.SnapshotComplete{t.Fatal(s)}}}
 if !found{t.Fatal("missing final status")}
 if q,err:=p.Pending();err!=nil||len(q)!=0{t.Fatal(q,err)}
}
