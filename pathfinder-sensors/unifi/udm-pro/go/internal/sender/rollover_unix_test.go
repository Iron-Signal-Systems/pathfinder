//go:build linux || freebsd || darwin

package sender
import(
 "context"
 "os"
 "path/filepath"
 "testing"
 "time"
)
func TestIndependentRolloverLaneFailure(t *testing.T){
 root,err:=filepath.EvalSymlinks(t.TempDir());if err!=nil{t.Fatal(err)}
 p,err:=OpenPool(filepath.Join(root,"pool"),1<<20);if err!=nil{t.Fatal(err)};defer p.Close()
 a,err:=OpenReleaseSpool(filepath.Join(root,"observations"),"Gateway","observations","5",1<<20);if err!=nil{t.Fatal(err)}
 h,err:=OpenReleaseSpool(filepath.Join(root,"health"),"Gateway","health","2",1<<20);if err!=nil{t.Fatal(err)}
 bad,err:=a.Publish("bad",[]byte("{}\n"));if err!=nil{t.Fatal(err)}
 if err=os.WriteFile(a.path(batchKey(bad.descriptor())),[]byte("broken"),0600);err!=nil{t.Fatal(err)}
 if _,err=h.Publish("healthy",[]byte("{}\n"));err!=nil{t.Fatal(err)}
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 events:=make(chan RolloverEvent,16)
 done:=make(chan error,1)
 go func(){done<-p.RunRollover(ctx,RolloverConfig{Interval:20*time.Millisecond,MaxReleasesPerIteration:8,Report:func(e RolloverEvent){select{case events<-e:default:}}},a,h)}()
 failed,progress:=false,false
 timer:=time.NewTimer(5*time.Second);defer timer.Stop()
 for !failed||!progress{
  select{
  case e:=<-events:if e.Stream=="observations"&&e.Err!=nil{failed=true};if e.Stream=="health"&&e.Moved==1&&e.Err==nil{progress=true}
  case <-timer.C:t.Fatal("peer rollover did not progress")
  }
 }
 cancel();if err=<-done;err!=nil{t.Fatal(err)}
 if _,err=os.Stat(a.path(batchKey(bad.descriptor())));err!=nil{t.Fatal("corrupt producer source was removed",err)}
 q,err:=p.Pending();if err!=nil||len(q)!=1||q[0].Stream!="health"{t.Fatal(q,err)}
}
func TestReducedSpoolLimitStillAllowsDrain(t *testing.T){
 root:=t.TempDir()
 s,err:=OpenReleaseSpool(filepath.Join(root,"spool"),"Gateway","health","2",1<<20);if err!=nil{t.Fatal(err)}
 raw:=append([]byte("{\"x\":\""),make([]byte,20000)...)
 for i:=len("{\"x\":\"");i<len(raw);i++{raw[i]='a'}
 raw=append(raw,[]byte("\"}\n")...)
 if _,err=s.Publish("old",raw);err!=nil{t.Fatal(err)}
 s,err=OpenReleaseSpool(s.root,s.sensor,s.stream,s.version,poolMetaLimit+1);if err!=nil{t.Fatal(err)}
 if _,err=s.Publish("new",[]byte("{}\n"));err==nil{t.Fatal("overfull spool admitted new release")}
 p,err:=OpenPool(filepath.Join(root,"pool"),1<<20);if err!=nil{t.Fatal(err)};defer p.Close()
 if n,err:=s.Handoff(p,1);err!=nil||n!=1{t.Fatal(n,err)}
}
