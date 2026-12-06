//go:build linux || freebsd || darwin

package sender

import(
 "bytes"
 "errors"
 "os"
 "path/filepath"
 "testing"
 "time"
)

func pipelineFixture(t *testing.T)(ActiveConfig,*ReleaseSpool){
 t.Helper()
 c,s:=activeFixture(t,1<<20)
 c.ManagedReceipts=true;c.LinkReleases=true;c.PipelineReleases=true;c.MaxRecords=1
 return c,s
}
func TestPipelineCollectsWhilePublisherStalled(t *testing.T){
 c,s:=pipelineFixture(t)
 w,err:=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
 defer w.Close()
 raw:=[]byte("{}\n")
 if _,err=w.Write(raw);err!=nil{t.Fatal(err)}
 first:=w.Stats().BatchID
 w.mu.Lock();err=w.detachLocked();w.mu.Unlock();if err!=nil{t.Fatal(err)}
 entered,release,done:=make(chan struct{}),make(chan struct{}),make(chan error,1)
 defer func(){select{case <-release:default:close(release)}}()
 go func(){
  done<-w.publishNext(func(src sourceArtifact)error{
   close(entered);<-release
   return s.publishSealedSource(src,true,&w.releaseAdmission)
  })
 }()
 select{case <-entered:case <-time.After(2*time.Second):t.Fatal("publisher did not start")}
 writeDone:=make(chan error,1)
 go func(){_,e:=w.Write(raw);writeDone<-e}()
 select{case err=<-writeDone:if err!=nil{t.Fatal(err)};case <-time.After(2*time.Second):t.Fatal("publisher held active writer mutex")}
 second:=w.Stats().BatchID
 if second==""||second==first{t.Fatal("second identity missing")}
 if n,err:=w.Write(raw);n!=0||!errors.Is(err,ErrPipelineCapacity){t.Fatal("third source admitted",n,err)}
 st:=w.Stats();if st.PendingBatches!=2||st.PendingRecords!=2||st.Written!=2{t.Fatal(st)}
 if err=w.Close();err==nil{t.Fatal("closed while publisher admitted")}
 close(release)
 if err=<-done;err!=nil{t.Fatal(err)}
 if err=w.Maintain(time.Now());err!=nil{t.Fatal(err)}
 if st=w.Stats();st.PendingBatches!=0||st.Released!=2{t.Fatal(st)}
 keys,_,err:=s.keysAndUsed();if err!=nil||len(keys)!=2{t.Fatal(keys,err)}
 ids:=map[string]bool{}
 for _,k:=range keys{r,b,err:=s.load(k);if err!=nil||!bytes.Equal(b,raw){t.Fatal(r,err)};ids[r.BatchID]=true}
 if !ids[first]||!ids[second]{t.Fatal(ids)}
}
func TestPipelineRestartRecoversTwoIdentities(t *testing.T){
 c,s:=pipelineFixture(t)
 w,err:=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
 raw:=[]byte("{}\n")
 if _,err=w.Write(raw);err!=nil{t.Fatal(err)}
 first:=w.Stats().BatchID
 if _,err=w.Write(raw);err!=nil{t.Fatal(err)}
 second:=w.Stats().BatchID
 // Abrupt process exit with older sealed2 and newer active2. Do not
 // perform Close: it would drain the sources rather than test recovery.
 if err=w.file.Sync();err!=nil{t.Fatal(err)}
 if err=w.file.Close();err!=nil{t.Fatal(err)}
 if err=w.lock.Close();err!=nil{t.Fatal(err)}
 w,err=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)};defer w.Close()
 if len(w.pending)!=2||w.pending[0].id!=first||w.pending[1].id!=second{t.Fatal(w.pending)}
 if _,err=w.Write(raw);!errors.Is(err,ErrPipelineCapacity){t.Fatal("recovery exceeded bound",err)}
 if err=w.Maintain(time.Now());err!=nil{t.Fatal(err)}
 if err=w.Maintain(time.Now());err!=nil{t.Fatal(err)}
 state,err:=s.readOrigin();if err!=nil||state.Closed!=2||state.Allocated!=2{t.Fatal(state,err)}
 if _,err=w.Write(raw);err!=nil{t.Fatal(err)}
 if w.id==first||w.id==second{t.Fatal("reused recovered identity")}
}
func TestPipelineRecoveryAfterUnlinkBeforeOriginClosure(t *testing.T){
 c,s:=pipelineFixture(t)
 w,err:=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
 if _,err=w.Write([]byte("{}\n"));err!=nil{t.Fatal(err)}
 if _,err=w.Write([]byte("{}\n"));err!=nil{t.Fatal(err)}
 first,second:=w.pending[0],w.id
 if err=s.publishSealedSource(first,true,&w.releaseAdmission);err!=nil{t.Fatal(err)}
 if err=os.Remove(first.path);err!=nil{t.Fatal(err)}
 if err=w.dirSync();err!=nil{t.Fatal(err)}
 w.file.Sync();w.file.Close();w.lock.Close()
 w,err=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)};defer w.Close()
 if len(w.pending)!=1||w.pending[0].id!=second{t.Fatal(w.pending)}
 state,err:=s.readOrigin();if err!=nil||state.Closed!=1||state.Allocated!=2{t.Fatal(state,err)}
 if err=w.Maintain(time.Now());err!=nil{t.Fatal(err)}
 keys,_,err:=s.keysAndUsed();if err!=nil||len(keys)!=2{t.Fatal(keys,err)}
}
func TestPipelineRecoveryOfAllocationWithoutFile(t *testing.T){
 c,s:=pipelineFixture(t)
 w,err:=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
 if _,err=w.Write([]byte("{}\n"));err!=nil{t.Fatal(err)}
 w.mu.Lock();err=w.detachLocked();w.mu.Unlock();if err!=nil{t.Fatal(err)}
 missing,err:=w.allocateOrigin();if err!=nil{t.Fatal(err)}
 w.lock.Close()
 w,err=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)};defer w.Close()
 if len(w.pending)!=2||w.pending[1].id!=missing||w.pending[1].path!=""{t.Fatal(w.pending)}
 if err=w.Maintain(time.Now());err!=nil{t.Fatal(err)}
 if _,err=w.Write([]byte("{}\n"));!errors.Is(err,ErrPipelineCapacity){t.Fatal("unclosed allocation skipped",err)}
 if err=w.Maintain(time.Now());err!=nil{t.Fatal(err)}
 if _,err=w.Write([]byte("{}\n"));err!=nil{t.Fatal(err)}
 if w.id==missing{t.Fatal("missing identity reused")}
}
func TestPipelineReceiptFenceAcrossBothSources(t *testing.T){
 c,s:=pipelineFixture(t)
 w,err:=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)};defer w.Close()
 p,err:=OpenPool(filepath.Join(filepath.Dir(c.Root),"pool"),1<<20);if err!=nil{t.Fatal(err)};defer p.Close()
 if _,err=w.Write([]byte("{}\n"));err!=nil{t.Fatal(err)}
 if _,err=w.Write([]byte("{}\n"));err!=nil{t.Fatal(err)}
 src:=w.pending[0]
 if err=s.publishSealedSource(src,true,&w.releaseAdmission);err!=nil{t.Fatal(err)}
 if n,err:=s.Handoff(p,1);err!=nil||n!=1{t.Fatal(n,err)}
 q,err:=p.Pending();if err!=nil||len(q)!=1{t.Fatal(q,err)}
 if err=p.Settle(q[0],successReceipt(q[0]));err!=nil{t.Fatal(err)}
 if n,err:=p.CompactReceipts(s,1);err!=nil||n!=0{t.Fatal("receipt removed before closure",n,err)}
 if err=w.Maintain(time.Now());err!=nil{t.Fatal(err)}
 if n,err:=s.Handoff(p,1);err!=nil||n!=1{t.Fatal(n,err)}
 if n,err:=p.CompactReceipts(s,1);err!=nil||n!=1{t.Fatal(n,err)}
 if err=w.Maintain(time.Now());err!=nil{t.Fatal(err)}
}
