//go:build linux || freebsd || darwin

package sender
import(
 "bytes"
 "errors"
 "os"
 "path/filepath"
 "testing"
)
func TestReleaseHandoffAndRestart(t *testing.T){
 root:=t.TempDir()
 s,err:=OpenReleaseSpool(filepath.Join(root,"observations"),"Gateway","observations","5",1<<20);if err!=nil{t.Fatal(err)}
 p,err:=OpenPool(filepath.Join(root,"pool"),1<<20);if err!=nil{t.Fatal(err)};defer p.Close()
 raw:=bytes.Repeat([]byte("{}\n"),100)
 a,err:=s.Publish("first",raw);if err!=nil{t.Fatal(err)}
 b,err:=s.Publish("second",raw);if err!=nil{t.Fatal(err)}
 if a==b{t.Fatal("distinct observations collapsed")}
 if _,err=s.Publish("first",[]byte("{\"x\":1}\n"));!errors.Is(err,ErrConflict){t.Fatal(err)}
 // Simulate a crash after stage and before producer unlink.
 d,encoded,err:=Seal(a.SensorID,a.Stream,a.SchemaVersion,a.BatchID,raw);if err!=nil{t.Fatal(err)}
 if _,err=p.Stage(d,encoded);err!=nil{t.Fatal(err)}
 if n,err:=s.Handoff(p,8);err!=nil||n!=2{t.Fatal(n,err)}
 pending,err:=p.Pending();if err!=nil||len(pending)!=2{t.Fatal(pending,err)}
 for _,r:=range []Release{a,b}{
  if _,err=os.Stat(s.path(batchKey(r.descriptor())));!errors.Is(err,os.ErrNotExist){t.Fatal("release not retired",err)}
 }
 if err=p.Settle(d,successReceipt(d));err!=nil{t.Fatal(err)}
 // Producer replay after settlement must not recreate the backlog.
 if _,err=s.Publish("first",raw);err!=nil{t.Fatal(err)}
 if n,err:=s.Handoff(p,8);err!=nil||n!=1{t.Fatal(n,err)}
 if q,err:=p.Pending();err!=nil||len(q)!=1{t.Fatal(q,err)}
}
func TestReleaseCapacityConflictAndCorruption(t *testing.T){
 root:=t.TempDir()
 s,err:=OpenReleaseSpool(filepath.Join(root,"health"),"Gateway","health","2",1<<20);if err!=nil{t.Fatal(err)}
 if _,err=OpenReleaseSpool(s.root,"Gateway","identity","1",1<<20);!errors.Is(err,ErrConflict){t.Fatal("lane identity not enforced",err)}
 p,err:=OpenPool(filepath.Join(root,"pool"),poolMetaLimit+1);if err!=nil{t.Fatal(err)};defer p.Close()
 r,err:=s.Publish("one",[]byte("{}\n"));if err!=nil{t.Fatal(err)}
 if n,err:=s.Handoff(p,1);n!=0||!errors.Is(err,ErrPoolCapacity){t.Fatal(n,err)}
 if _,_,err=s.load(batchKey(r.descriptor()));err!=nil{t.Fatal("capacity lost source",err)}
 if _,err=s.Publish("bad",[]byte("not-json\n"));err==nil{t.Fatal("malformed accepted")}
 if err=os.WriteFile(s.path(batchKey(r.descriptor())),[]byte("corrupt"),0600);err!=nil{t.Fatal(err)}
 if n,err:=s.Handoff(p,1);n!=0||err==nil{t.Fatal("corrupt release retired",n,err)}
 if _,err=os.Stat(s.path(batchKey(r.descriptor())));err!=nil{t.Fatal("corrupt release deleted",err)}
}
