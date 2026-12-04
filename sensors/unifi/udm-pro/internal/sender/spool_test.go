package sender

import (
    "bytes"
    "errors"
    "os"
    "path/filepath"
    "testing"
)

func TestSpoolRestartAndSettlement(t *testing.T){
    root:=filepath.Join(t.TempDir(),"spool")
    s,e:=OpenSpool(root,1<<20);if e!=nil{t.Fatal(e)}
    d,b,e:=Seal("gateway","observations","5","one",[]byte("{}\n"));if e!=nil{t.Fatal(e)}
    if e=s.Stage(d,b);e!=nil{t.Fatal(e)}
    if e=s.Stage(d,b);e!=nil{t.Fatal(e)}
    if other,e:=OpenSpool(root,1<<20);e==nil{other.Close();t.Fatal("second owner")}
    d2,b2,e:=Seal("gateway","observations","5","one",[]byte("{\"a\":1}\n"));if e!=nil{t.Fatal(e)}
    if e=s.Stage(d2,b2);!errors.Is(e,ErrConflict){t.Fatal(e)}
    if e=s.Close();e!=nil{t.Fatal(e)}
    s,e=OpenSpool(root,1<<20);if e!=nil{t.Fatal(e)};defer s.Close()
    got,e:=s.Load(d);if e!=nil||!bytes.Equal(got,b){t.Fatal(e)}
    r:=Receipt{SensorID:d.SensorID,Stream:d.Stream,BatchID:d.BatchID,SHA256:d.PayloadSHA256,RecordCount:d.RecordCount}
    bad:=r;bad.RecordCount++
    if e=s.Settle(d,bad);!errors.Is(e,ErrReceipt){t.Fatal(e)}
    if _,e=s.Load(d);e!=nil{t.Fatal("mismatched receipt reclaimed payload",e)}
    if e=s.Settle(d,r);e!=nil{t.Fatal(e)}
    if _,e=os.Stat(filepath.Join(root,spoolKey(d),"payload"));!errors.Is(e,os.ErrNotExist){t.Fatal("payload remains",e)}
    if e=s.Close();e!=nil{t.Fatal(e)}
    s,e=OpenSpool(root,1<<20);if e!=nil{t.Fatal(e)};defer s.Close()
    v,e:=s.Entries();if e!=nil||len(v)!=1||v[0].Receipt==nil||*v[0].Receipt!=r{t.Fatal(v,e)}
    r.AlreadyPreserved=true
    if e=s.Settle(d,r);e!=nil{t.Fatal(e)}
    if e=s.Stage(d,b);e!=nil{t.Fatal(e)}
    if _,e=s.Load(d);e==nil{t.Fatal("settled batch resurrected")}
}
func TestSpoolCapacityAndCorruption(t *testing.T){
    root:=filepath.Join(t.TempDir(),"spool")
    s,e:=OpenSpool(root,20000);if e!=nil{t.Fatal(e)};defer s.Close()
    d,b,e:=Seal("gateway","health","2","one",[]byte("{}\n"));if e!=nil{t.Fatal(e)}
    if e=s.Stage(d,b);e!=nil{t.Fatal(e)}
    next,nb,e:=Seal("gateway","health","2","two",[]byte("{}\n"));if e!=nil{t.Fatal(e)}
    if e=s.Stage(next,nb);!errors.Is(e,ErrSpoolFull){t.Fatal(e)}
    if _,e=s.Load(d);e!=nil{t.Fatal("capacity evicted pending evidence",e)}
    if e=os.WriteFile(filepath.Join(root,spoolKey(d),"payload"),[]byte("bad"),0600);e!=nil{t.Fatal(e)}
    if e=s.Close();e!=nil{t.Fatal(e)}
    if s,e=OpenSpool(root,20000);e==nil{s.Close();t.Fatal("corrupt spool recovered as valid")}
}
func TestSpoolRecoveryUnpublishedAndReceiptBeforeUnlink(t *testing.T){
    root:=filepath.Join(t.TempDir(),"spool")
    s,e:=OpenSpool(root,1<<20);if e!=nil{t.Fatal(e)}
    d,b,e:=Seal("gateway","identity","1","one",[]byte("{}\n"));if e!=nil{t.Fatal(e)}
    if e=s.Stage(d,b);e!=nil{t.Fatal(e)}
    tmp,e:=os.MkdirTemp(root,".stage-");if e!=nil{t.Fatal(e)}
    if e=os.WriteFile(filepath.Join(tmp,"payload"),b,0600);e!=nil{t.Fatal(e)}
    dir:=filepath.Join(root,spoolKey(d))
    if e=os.WriteFile(filepath.Join(dir,".receipt.tmp"),[]byte("partial"),0600);e!=nil{t.Fatal(e)}
    if e=s.Close();e!=nil{t.Fatal(e)}
    s,e=OpenSpool(root,1<<20);if e!=nil{t.Fatal(e)};defer s.Close()
    if _,e=os.Stat(tmp);!errors.Is(e,os.ErrNotExist){t.Fatal("unpublished stage remains",e)}
    if _,e=s.Load(d);e!=nil{t.Fatal("partial receipt lost payload",e)}
    r:=Receipt{SensorID:d.SensorID,Stream:d.Stream,BatchID:d.BatchID,SHA256:d.PayloadSHA256,RecordCount:d.RecordCount}
    if e=s.Settle(d,r);e!=nil{t.Fatal(e)}
    // Simulate a durable receipt with an unlink that did not survive.
    if e=writeNew(filepath.Join(dir,"payload"),b);e!=nil{t.Fatal(e)}
    if e=s.Close();e!=nil{t.Fatal(e)}
    s,e=OpenSpool(root,1<<20);if e!=nil{t.Fatal(e)};defer s.Close()
    if _,e=s.Load(d);e==nil{t.Fatal("settled entry resent")}
    if e=s.Settle(d,r);e!=nil{t.Fatal(e)}
    if _,e=os.Stat(filepath.Join(dir,"payload"));!errors.Is(e,os.ErrNotExist){t.Fatal(e)}
}
