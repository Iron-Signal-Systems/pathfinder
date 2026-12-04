//go:build linux || freebsd || darwin

package sender

import (
 "path/filepath"
 "testing"
)
func TestPendingIndexTracksDurableMutations(t *testing.T){
 root:=filepath.Join(t.TempDir(),"pool")
 p,err:=OpenPool(root,1<<20);if err!=nil{t.Fatal(err)}
 defer func(){p.Close()}()
 d,b,err:=Seal("Gateway","observations","5","one",[]byte("{}\n"));if err!=nil{t.Fatal(err)}
 check:=func(n int){
  t.Helper()
  if !p.headersValid||len(p.headers)!=n{t.Fatal("cache membership",p.headersValid,len(p.headers))}
  h,err:=p.pendingHeaders();if err!=nil||len(h)!=n{t.Fatal(h,err)}
  if n==1&&h[0].d!=d{t.Fatal("descriptor changed")}
 }
 check(0)
 if _,err=p.Stage(d,b);err!=nil{t.Fatal(err)}
 check(1)
 if _,err=p.Stage(d,b);err!=nil{t.Fatal(err)}
 check(1)
 p.headersValid=false
 if h,err:=p.pendingHeaders();err!=nil||len(h)!=1{t.Fatal(h,err)}
 check(1)
 if err=p.Close();err!=nil{t.Fatal(err)}
 p,err=OpenPool(root,1<<20);if err!=nil{t.Fatal(err)}
 check(1)
 if err=p.Settle(d,successReceipt(d));err!=nil{t.Fatal(err)}
 check(0)
 if err=p.Settle(d,successReceipt(d));err!=nil{t.Fatal(err)}
 check(0)
}
