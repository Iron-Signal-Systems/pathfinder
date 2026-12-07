//go:build linux || freebsd || darwin

package sender

import(
 "context"
 "io"
 "path/filepath"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
)

type containerServiceTransport struct{}
func(containerServiceTransport) DeliverBulkBody(ctx context.Context,p bulk.Plan,open func()(io.ReadCloser,error))(bulk.Response,error){
 f,e:=open();if e!=nil{return bulk.Response{},e}
 defer f.Close()
 plan,e:=bulk.ReadManifest(f,bulk.MaxWireBytes);if e!=nil||plan.ID!=p.ID{return bulk.Response{},ErrConflict}
 if e=bulk.ReadMembers(f,plan,func(_ bulk.Descriptor,_ []byte)error{return ctx.Err()});e!=nil{return bulk.Response{},e}
 return containerTestResponse(DurableContainer{Plan:p}),nil
}
func TestContainerRuntimeFourLanes(t *testing.T){testContainerRuntimeLanes(t,deliveryStreams)}
func TestContainerRuntimePassiveLanes(t *testing.T){testContainerRuntimeLanes(t,[]string{"observations","health"})}
func testContainerRuntimeLanes(t *testing.T,streams []string){
 root:=t.TempDir()
 p,e:=OpenContainerPool(filepath.Join(root,"pool"),128<<20,8<<20,nil,"Gateway");if e!=nil{t.Fatal(e)}
 defer p.Close()
 var lanes []*ReleaseSpool
 for _,stream:=range streams{
  v:="1";if stream=="observations"{v=ManagedObservationVersion}else if stream=="health"{v="2"}
  s,e:=OpenReleaseSpool(filepath.Join(root,stream),"Gateway",stream,v,1<<20);if e!=nil{t.Fatal(e)}
  if _,e=s.Publish("batch",[]byte("{}\n"));e!=nil{t.Fatal(e)}
  lanes=append(lanes,s)
 }
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 statuses:=make(chan ServiceStatus,64)
 done:=make(chan error,1)
 cfg:=ServiceConfig{Delivery:DeliveryConfig{BulkBytes:8<<20,Workers:1,PollInterval:5*time.Millisecond,RetryBackoff:20*time.Millisecond,TransferTimeout:time.Second},
 Rollover:RolloverConfig{Interval:20*time.Millisecond,MaxReleasesPerIteration:8,MaxReceiptsPerIteration:8},HealthInterval:20*time.Millisecond,
 Emit:func(s ServiceStatus)error{select{case statuses<-s:default:};return nil}}
 go func(){done<-p.RunContainerService(ctx,cfg,containerServiceTransport{},lanes...)}()
 timeout:=time.NewTimer(10*time.Second);defer timeout.Stop()
 for{
  select{
  case s:=<-statuses:
   if s.Containers!=nil&&s.Containers.Settled==uint64(len(streams)){cancel();goto finish}
  case e:=<-done:t.Fatal("service exited",e)
  case <-timeout.C:t.Fatal("service did not settle all lanes")
  }
 }
 finish:
 if e=<-done;e!=nil{t.Fatal(e)}
 q,e:=p.PendingContainers();if e!=nil||len(q)!=0{t.Fatal(q,e)}
 found:=false
 for len(statuses)>0{if s:=<-statuses;s.Final{found=true;if s.Containers==nil||s.Containers.Settled!=uint64(len(streams)){t.Fatal(s)}}}
 if !found{t.Fatal("missing final snapshot")}
}
