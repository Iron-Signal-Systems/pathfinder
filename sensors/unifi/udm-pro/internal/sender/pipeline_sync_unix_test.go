//go:build linux || freebsd || darwin

package sender

import(
 "context"
 "testing"
 "time"
)

func TestPipelineIdleSyncDuringStalledPublication(t *testing.T){
 c,s:=pipelineFixture(t);c.MaxRecords=2;c.SyncInterval=10*time.Millisecond
 w,err:=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
 defer w.Close()
 for i:=0;i<2;i++{if _,err=w.Write([]byte("{}\n"));err!=nil{t.Fatal(err)}}
 w.mu.Lock();err=w.detachLocked();w.mu.Unlock();if err!=nil{t.Fatal(err)}
 entered,release,finished:=make(chan struct{}),make(chan struct{}),make(chan error,1)
 go func(){finished<-w.publishNext(func(src sourceArtifact)error{
  close(entered);<-release
  return s.publishSealedSource(src,true,&w.releaseAdmission)
 })}()
 defer func(){select{case <-release:default:close(release)}}()
 select{case <-entered:case <-time.After(time.Second):t.Fatal("publication not admitted")}
 if _,err=w.Write([]byte("{}\n"));err!=nil{t.Fatal(err)}
 before:=w.Stats().Syncs
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 done:=make(chan error,1)
 go func(){done<-w.RunMaintenance(ctx,nil)}()
 deadline:=time.Now().Add(time.Second)
 for w.Stats().Syncs<=before{
  if time.Now().After(deadline){t.Fatal("idle active synchronization blocked by publication")}
  time.Sleep(time.Millisecond)
 }
 cancel()
 if err=<-done;err!=nil{t.Fatal(err)}
 close(release)
 if err=<-finished;err!=nil{t.Fatal(err)}
 if err=w.Close();err!=nil{t.Fatal(err)}
}
