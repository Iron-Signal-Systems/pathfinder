//go:build linux || freebsd || darwin

package sender
import(
 "errors"
 "os"
 "path/filepath"
 "testing"
 "time"
)
func TestManagedReceiptCompactionReplayFence(t *testing.T){
 c,s:=activeFixture(t,1<<20);c.ManagedReceipts=true
 p,err:=OpenPool(filepath.Join(filepath.Dir(c.Root),"pool"),1<<20);if err!=nil{t.Fatal(err)};defer p.Close()
 w,err:=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
 raw:=[]byte("{}\n")
 if _,err=w.Write(raw);err!=nil{t.Fatal(err)}
 id:=w.Stats().BatchID
 // Simulate interrupted active publication, with sender and receiver
 // already completing custody while the source still exists.
 if err=w.sealLocked();err!=nil{t.Fatal(err)}
 if _,err=s.publishRelease(id,raw,true);err!=nil{t.Fatal(err)}
 if n,err:=s.Handoff(p,1);err!=nil||n!=1{t.Fatal(n,err)}
 q,err:=p.Pending();if err!=nil||len(q)!=1{t.Fatal(q,err)}
 if err=p.Settle(q[0],successReceipt(q[0]));err!=nil{t.Fatal(err)}
 if n,err:=p.CompactReceipts(s,8);err!=nil||n!=0{t.Fatal("replayable receipt removed",n,err)}
 w.lock.Close()
 w,err=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
 if w.Stats().BatchID!=id{t.Fatal("changed recovered ID")}
 if err=w.Maintain(time.Now());err!=nil{t.Fatal(err)}
 // Active is closed, but replayable release exists; still retain ACK.
 if n,err:=p.CompactReceipts(s,8);err!=nil||n!=0{t.Fatal("release receipt removed",n,err)}
 if n,err:=s.Handoff(p,1);err!=nil||n!=1{t.Fatal(n,err)}
 if n,err:=p.CompactReceipts(s,8);err!=nil||n!=1{t.Fatal(n,err)}
 if _,err=p.receipt(batchKey(q[0]));!errors.Is(err,os.ErrNotExist){t.Fatal(err)}
 if _,err=s.Publish(id,raw);!errors.Is(err,ErrConflict){t.Fatal("old ID replay accepted",err)}
 if _,err=w.Write(raw);err!=nil{t.Fatal(err)}
 if w.Stats().BatchID==id{t.Fatal("sequence reused")}
 if err=w.Close();err!=nil{t.Fatal(err)}
}
func TestLegacyReceiptsNotCompacted(t *testing.T){
 c,s:=activeFixture(t,1<<20)
 p,err:=OpenPool(filepath.Join(filepath.Dir(c.Root),"pool"),1<<20);if err!=nil{t.Fatal(err)};defer p.Close()
 d,b,err:=Seal(s.sensor,s.stream,s.version,"legacy",[]byte("{}\n"));if err!=nil{t.Fatal(err)}
 if _,err=p.Stage(d,b);err!=nil{t.Fatal(err)}
 if err=p.Settle(d,successReceipt(d));err!=nil{t.Fatal(err)}
 if n,err:=p.CompactReceipts(s,1);err!=nil||n!=0{t.Fatal(n,err)}
 if _,err=p.receipt(batchKey(d));err!=nil{t.Fatal(err)}
}
func TestOriginRecoversAllocationWithoutActive(t *testing.T){
 c,s:=activeFixture(t,1<<20);c.ManagedReceipts=true
 w,err:=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
 id,err:=w.allocateOrigin();if err!=nil{t.Fatal(err)}
 // Crash after durable allocation, before creating active source.
 w.lock.Close()
 w,err=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
 if _,err=w.Write([]byte("{}\n"));err!=nil{t.Fatal(err)}
 if w.Stats().BatchID==id{t.Fatal("allocated identity reused")}
 if err=w.Close();err!=nil{t.Fatal(err)}
}
