//go:build linux || freebsd || darwin

package sender
import(
 "errors"
 "path/filepath"
 "testing"
 "time"
)
func TestManagedReleaseConservativeCapacity(t *testing.T){
 c,s:=activeFixture(t,1<<20)
 c.ManagedReceipts=true
 c.MaxRecords=1
 w,err:=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)};defer w.Close()
 p,err:=OpenPool(filepath.Join(filepath.Dir(c.Root),"pool"),1<<20);if err!=nil{t.Fatal(err)};defer p.Close()
 publish:=func(){
  t.Helper()
  if _,err:=w.Write([]byte("{}\n"));err!=nil{t.Fatal(err)}
  if err:=w.Maintain(time.Now());err!=nil{t.Fatal(err)}
 }
 publish()
 if !w.releaseAdmission.valid||w.releaseAdmission.upper<=0{t.Fatal("missing admission bound")}
 first:=w.releaseAdmission.upper
 if n,err:=s.Handoff(p,1);err!=nil||n!=1{t.Fatal(n,err)}
 // Sender deletes the original; producer deliberately retains its
 // conservative charge until a fresh scan is required.
 if w.releaseAdmission.upper!=first{t.Fatal("unobserved deletion granted capacity")}
 publish()
 if w.releaseAdmission.upper<=first{t.Fatal("new release not charged")}
 _,actual,err:=s.keysAndUsed();if err!=nil||actual>=w.releaseAdmission.upper{t.Fatal(actual,err)}
 // Force reconciliation near the ceiling. Enough actual room remains.
 s.limit=w.releaseAdmission.upper+1
 if n,err:=s.Handoff(p,1);err!=nil||n!=1{t.Fatal(n,err)}
 publish()
 _,actual,err=s.keysAndUsed();if err!=nil||actual!=w.releaseAdmission.upper{t.Fatal("capacity reconciliation",actual,w.releaseAdmission.upper,err)}
 s.limit=actual
 if _,err=w.Write([]byte("{}\n"));err!=nil{t.Fatal(err)}
 if err=w.Maintain(time.Now());!errors.Is(err,ErrSpoolCapacity){t.Fatal("over-limit release admitted",err)}
 if n,err:=s.Handoff(p,1);err!=nil||n!=1{t.Fatal(n,err)}
 // Restore sufficient capacity for the exact retained sealed source.
 s.limit=1<<20
 if err=w.Maintain(time.Now());err!=nil{t.Fatal(err)}
}
