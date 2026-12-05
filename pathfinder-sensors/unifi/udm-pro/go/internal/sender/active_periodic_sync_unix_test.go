//go:build linux || freebsd || darwin

package sender

import(
 "bytes"
 "errors"
 "os"
 "sync"
 "testing"
 "time"
)

// A deterministic slow sync is injected only at the private maintenance
// boundary. The actual final seal and all writes use the real filesystem.
func TestPeriodicSyncDoesNotBlockCaptureAndJoinsBeforeSeal(t *testing.T){
 c,s:=activeFixture(t,1<<20)
 c.ManagedReceipts=true;c.LinkReleases=true;c.RecordTimeOnly=true;c.MaxBytes=1024;c.MaxRecords=3
 w,err:=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
 raw:=[]byte("{}\n")
 if _,err=w.Write(raw);err!=nil{t.Fatal(err)}
 entered,release:=make(chan struct{}),make(chan struct{})
 var once sync.Once
 unblock:=func(){once.Do(func(){close(release)})}
 defer unblock()
 result:=make(chan error,1)
 go func(){
  w.mu.Lock();defer w.mu.Unlock()
  result<-w.periodicSyncLocked(time.Now(),func(f *os.File)error{close(entered);<-release;return f.Sync()})
 }()
 select{case <-entered:case <-time.After(5*time.Second):t.Fatal("periodic sync did not start")}
 wrote:=make(chan error,1)
 go func(){_,e:=w.Write(raw);if e==nil{_,e=w.Write(raw)};wrote<-e}()
 select{case e:=<-wrote:if e!=nil{t.Fatal(e)};case <-time.After(2*time.Second):t.Fatal("capture blocked during periodic sync")}
 // A concurrent non-rollover maintenance call may not admit another sync.
 // Test that directly, before starting the rollover.
 duplicate:=make(chan error,1)
 go func(){w.mu.Lock();defer w.mu.Unlock();duplicate<-w.periodicSyncLocked(time.Now(),func(*os.File)error{return errors.New("overlapping sync")})}()
 select{case e:=<-duplicate:if e!=nil{t.Fatal(e)};case <-time.After(2*time.Second):t.Fatal("duplicate sync did not defer")}
 sealed:=make(chan error,1)
 go func(){sealed<-w.Maintain(time.Now())}()
 select{case e:=<-sealed:t.Fatal("sealed before sync completion",e);case <-time.After(50*time.Millisecond):}
 unblock()
 select{case e:=<-sealed:if e!=nil{t.Fatal(e)};case <-time.After(5*time.Second):t.Fatal("rollover deadlocked")}
 select{case e:=<-result:if e!=nil{t.Fatal(e)};case <-time.After(5*time.Second):t.Fatal("periodic completion deadlocked")}
 if st:=w.Stats();st.Syncs!=2||st.Released!=3{t.Fatal(st)}
 keys,_,e:=s.keysAndUsed();if e!=nil||len(keys)!=1{t.Fatal(keys,e)}
 r,p,e:=s.load(keys[0]);if e!=nil||r.RecordCount!=3||!bytes.Equal(p,bytes.Repeat(raw,3)){t.Fatal(r,e)}
 if e=w.Close();e!=nil{t.Fatal(e)}
}

func TestPeriodicSyncFailureRetainsSource(t *testing.T){
 c,s:=activeFixture(t,1<<20)
 c.ManagedReceipts=true;c.LinkReleases=true;c.RecordTimeOnly=true;c.MaxBytes=1024;c.MaxRecords=1
 w,e:=OpenActiveWriter(c,s);if e!=nil{t.Fatal(e)}
 if _,e=w.Write([]byte("{}\n"));e!=nil{t.Fatal(e)}
 path:=w.path
 fault:=errors.New("injected fsync error")
 w.mu.Lock()
 e=w.periodicSyncLocked(time.Now(),func(*os.File)error{return fault})
 w.mu.Unlock()
 if !errors.Is(e,fault){t.Fatal(e)}
 if _,e=w.Write([]byte("{}\n"));e==nil{t.Fatal("write admitted after sync failure")}
 if e=w.Maintain(time.Now());e==nil{t.Fatal("rollover admitted after sync failure")}
 if e=w.Close();e==nil{t.Fatal("close hid sync failure")}
 if _,e=os.Stat(path);e!=nil{t.Fatal("source lost",e)}
 keys,_,e:=s.keysAndUsed();if e!=nil||len(keys)!=0{t.Fatal("failed source published",keys,e)}
}

func TestCloseJoinsPeriodicSync(t *testing.T){
 c,s:=activeFixture(t,1<<20)
 w,e:=OpenActiveWriter(c,s);if e!=nil{t.Fatal(e)}
 if _,e=w.Write([]byte("{}\n"));e!=nil{t.Fatal(e)}
 entered,release:=make(chan struct{}),make(chan struct{})
 var once sync.Once
 unblock:=func(){once.Do(func(){close(release)})}
 defer unblock()
 synced:=make(chan error,1)
 go func(){w.mu.Lock();defer w.mu.Unlock();synced<-w.periodicSyncLocked(time.Now(),func(f *os.File)error{close(entered);<-release;return f.Sync()})}()
 select{case <-entered:case <-time.After(5*time.Second):t.Fatal("sync not started")}
 closed:=make(chan error,1)
 go func(){closed<-w.Close()}()
 select{case e:=<-closed:t.Fatal("close raced sync",e);case <-time.After(50*time.Millisecond):}
 unblock()
 select{case e:=<-closed:if e!=nil{t.Fatal(e)};case <-time.After(5*time.Second):t.Fatal("close deadlocked")}
 select{case e:=<-synced:if e!=nil{t.Fatal(e)};case <-time.After(5*time.Second):t.Fatal("sync deadlocked")}
}
