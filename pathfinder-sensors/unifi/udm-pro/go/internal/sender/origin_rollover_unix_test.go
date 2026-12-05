//go:build linux || freebsd || darwin

package sender

import(
 "context"
 "path/filepath"
 "testing"
 "time"
)
func TestManagedRolloverReclaimsBoundedReceipts(t *testing.T){
 c,s:=activeFixture(t,1<<20);c.ManagedReceipts=true;c.MaxRecords=1
 p,err:=OpenPool(filepath.Join(filepath.Dir(c.Root),"pool"),1<<20);if err!=nil{t.Fatal(err)};defer p.Close()
 w,err:=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
 for i:=0;i<3;i++{
  if _,err=w.Write([]byte("{}\n"));err!=nil{t.Fatal(err)}
  if err=w.Maintain(time.Now());err!=nil{t.Fatal(err)}
 }
 if err=w.Close();err!=nil{t.Fatal(err)}
 if n,err:=s.Handoff(p,8);err!=nil||n!=3{t.Fatal(n,err)}
 q,err:=p.Pending();if err!=nil||len(q)!=3{t.Fatal(q,err)}
 for _,d:=range q{if err=p.Settle(d,successReceipt(d));err!=nil{t.Fatal(err)}}
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 events:=make(chan RolloverEvent,16)
 done:=make(chan error,1)
 go func(){done<-p.RunRollover(ctx,RolloverConfig{Interval:10*time.Millisecond,MaxReleasesPerIteration:8,MaxReceiptsPerIteration:1,Report:func(e RolloverEvent){select{case events<-e:default:}}},s)}()
 total:=0
 deadline:=time.NewTimer(5*time.Second);defer deadline.Stop()
 for total<3{
  select{
  case e:=<-events:if e.Err!=nil||e.ReceiptsReclaimed>1{t.Fatal(e)};total+=e.ReceiptsReclaimed
  case <-deadline.C:t.Fatal("receipt cleanup did not progress",total)
  }
 }
 cancel();if err=<-done;err!=nil{t.Fatal(err)}
}
