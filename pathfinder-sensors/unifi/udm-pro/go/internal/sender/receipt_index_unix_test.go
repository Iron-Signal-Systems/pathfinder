//go:build linux || freebsd || darwin

package sender

import(
 "os"
 "path/filepath"
 "testing"
)
func TestReceiptIndexCompactionAndRecovery(t *testing.T){
 c,s:=activeFixture(t,1<<20);c.ManagedReceipts=true
 w,err:=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
 if _,err=w.Write([]byte("{}\n"));err!=nil{t.Fatal(err)}
 if err=w.Close();err!=nil{t.Fatal(err)}
 root:=filepath.Join(filepath.Dir(c.Root),"pool")
 p,err:=OpenPool(root,1<<20);if err!=nil{t.Fatal(err)};defer func(){p.Close()}()
 if n,err:=s.Handoff(p,1);err!=nil||n!=1{t.Fatal(n,err)}
 q,err:=p.Pending();if err!=nil||len(q)!=1{t.Fatal(q,err)}
 if err=p.Settle(q[0],successReceipt(q[0]));err!=nil{t.Fatal(err)}
 other,b,err:=Seal("Gateway","health","2","legacy",[]byte("{}\n"));if err!=nil{t.Fatal(err)}
 if _,err=p.Stage(other,b);err!=nil{t.Fatal(err)}
 if err=p.Settle(other,successReceipt(other));err!=nil{t.Fatal(err)}
 if err=p.Close();err!=nil{t.Fatal(err)}
 p,err=OpenPool(root,1<<20);if err!=nil{t.Fatal(err)}
 if !p.receiptsValid||len(p.receipts[receiptLane(s.sensor,s.stream,s.version)])!=1{t.Fatal("missing recovered receipt index")}
 // A foreign corrupt receipt must not be read in ordinary compaction
 // of a different lane. Full recovery still detects it.
 if err=os.WriteFile(p.path(batchKey(other),".ack"),[]byte("invalid"),0600);err!=nil{t.Fatal(err)}
 if n,err:=p.CompactReceipts(s,1);err!=nil||n!=1{t.Fatal(n,err)}
 if len(p.receipts[receiptLane(s.sensor,s.stream,s.version)])!=0{t.Fatal("retired receipt still indexed")}
 if _,err=os.Stat(p.path(batchKey(other),".ack"));err!=nil{t.Fatal("foreign receipt removed",err)}
 if err=p.Close();err!=nil{t.Fatal(err)}
 if _,err=OpenPool(root,1<<20);err==nil{t.Fatal("corrupt receipt accepted on restart")}
}
