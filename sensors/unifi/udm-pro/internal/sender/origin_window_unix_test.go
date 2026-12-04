//go:build linux || freebsd || darwin

package sender

import(
 "errors"
 "os"
 "path/filepath"
 "testing"
)
func TestTwoOriginWindowCannotCloseAcrossReplayableSource(t *testing.T){
 c,s:=activeFixture(t,1<<20);c.ManagedReceipts=true;c.LinkReleases=true
 w,err:=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)};defer w.Close()
 // Test the origin state machine in isolation before exercising runtime.
 w.cfg.PipelineReleases=true
 if err=w.initOrigin();err!=nil{t.Fatal(err)}
 a,err:=w.allocateOrigin();if err!=nil{t.Fatal(err)}
 path:=filepath.Join(c.Root,a+".sealed2")
 if err=os.WriteFile(path,[]byte("sealed fixture"),0600);err!=nil{t.Fatal(err)}
 b,err:=w.allocateOrigin();if err!=nil{t.Fatal(err)}
 if _,err=w.allocateOrigin();err==nil{t.Fatal("third outstanding identity admitted")}
 if err=w.checkOriginID(a);err!=nil{t.Fatal(err)}
 if err=w.checkOriginID(b);err!=nil{t.Fatal(err)}
 if err=w.closeOrigin(b);!errors.Is(err,ErrConflict){t.Fatal("newer closure skipped older sequence",err)}
 if err=w.closeOrigin(a);err==nil{t.Fatal("replayable source closed")}
 if err=os.Remove(path);err!=nil{t.Fatal(err)}
 if err=w.closeOrigin(a);err!=nil{t.Fatal(err)}
 if err=w.checkOriginID(a);!errors.Is(err,ErrConflict){t.Fatal("closed identity replayable",err)}
 if err=w.closeOrigin(b);err!=nil{t.Fatal(err)}
 state,err:=s.readOrigin();if err!=nil||state.Format!=originV2||state.Closed!=2||state.Allocated!=2{t.Fatal(state,err)}
}
func TestPipelineOriginUpgradeGate(t *testing.T){
 c,s:=activeFixture(t,1<<20);c.ManagedReceipts=true;c.LinkReleases=true
 w,err:=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
 if _,err=w.Write([]byte("{}\n"));err!=nil{t.Fatal(err)}
 w.cfg.PipelineReleases=true
 if err=w.initOrigin();err==nil{t.Fatal("upgrade with open legacy identity admitted")}
 w.cfg.PipelineReleases=false
 if err=w.Close();err!=nil{t.Fatal(err)}
 c.PipelineReleases=true
 w,err=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
 if err=w.Close();err!=nil{t.Fatal(err)}
 c.PipelineReleases=false
 if _,err=OpenActiveWriter(c,s);err==nil{t.Fatal("single batch writer admitted pipeline origin")}
}
