//go:build linux || freebsd || darwin

package sender

import(
 "errors"
 "path/filepath"
 "testing"
)
func TestPoolIncrementalAccountingReconciles(t *testing.T){
 c,lane:=activeFixture(t,1<<20);c.ManagedReceipts=true
 p,err:=OpenPool(filepath.Join(filepath.Dir(c.Root),"pool"),1<<20);if err!=nil{t.Fatal(err)};defer p.Close()
 verify:=func(){
  t.Helper()
  if !p.accountingValid{t.Fatal("unexpected accounting rescan required")}
  got:=p.accounted
  p.accountingValid=false
  actual,err:=p.used()
  if err!=nil||got!=actual{t.Fatal("incremental accounting mismatch",got,actual,err)}
 }
 w,err:=OpenActiveWriter(c,lane);if err!=nil{t.Fatal(err)}
 if _,err=w.Write([]byte("{}\n"));err!=nil{t.Fatal(err)}
 if err=w.Close();err!=nil{t.Fatal(err)}
 if n,err:=lane.Handoff(p,1);err!=nil||n!=1{t.Fatal(n,err)}
 verify()
 q,err:=p.Pending();if err!=nil||len(q)!=1{t.Fatal(q,err)}
 d:=q[0]
 b,err:=p.Load(d);if err!=nil{t.Fatal(err)}
 if _,err=p.Stage(d,b);err!=nil{t.Fatal(err)}
 verify()
 if err=p.Settle(d,successReceipt(d));err!=nil{t.Fatal(err)}
 verify()
 if err=p.Settle(d,successReceipt(d));err!=nil{t.Fatal(err)}
 verify()
 if n,err:=p.CompactReceipts(lane,1);err!=nil||n!=1{t.Fatal(n,err)}
 verify()
 if p.accounted!=0{t.Fatal("settled pool still charged",p.accounted)}
 // A lower configured limit must not prevent reopening or drainage.
 d,b,err=Seal("Gateway","observations","5","capacity",[]byte("{}\n"));if err!=nil{t.Fatal(err)}
 if _,err=p.Stage(d,b);err!=nil{t.Fatal(err)}
 p.limit=poolMetaLimit+1
 other,otherBytes,err:=Seal("Gateway","observations","5","another",[]byte("{}\n"));if err!=nil{t.Fatal(err)}
 if _,err=p.Stage(other,otherBytes);!errors.Is(err,ErrPoolCapacity){t.Fatal(err)}
 if err=p.Settle(d,successReceipt(d));err!=nil{t.Fatal(err)}
 verify()
}
