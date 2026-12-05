//go:build linux || freebsd || darwin

package sender
import(
 "errors"
 "path/filepath"
 "testing"
 "time"
)
func TestBudgetedProducerToPool(t *testing.T){
 root,err:=filepath.EvalSymlinks(t.TempDir());if err!=nil{t.Fatal(err)}
 b,err:=OpenVolumeBudget(filepath.Join(root,"budget"),1,volumeOverhead);if err!=nil{t.Fatal(err)}
 s,err:=OpenReleaseSpoolWithBudget(filepath.Join(root,"release"),"Gateway","observations","5",1<<20,b);if err!=nil{t.Fatal(err)}
 p,err:=OpenPoolWithBudget(filepath.Join(root,"pool"),1<<20,b);if err!=nil{t.Fatal(err)};defer p.Close()
 c:=ActiveConfig{Root:filepath.Join(root,"active"),MaxBytes:1024,MaxRecords:2,RolloverInterval:time.Minute,SyncInterval:time.Second,Budget:b}
 w,err:=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
 if _,err=w.Write([]byte("{}\n"));err!=nil{t.Fatal(err)}
 lock,err:=b.lock();if err!=nil{t.Fatal(err)}
 n,err:=b.liveReservations();lock.Close()
 if err!=nil||n!=1024+volumeOverhead{t.Fatal("active budget",n,err)}
 if _,err=w.Write([]byte("{}\n"));err!=nil{t.Fatal(err)}
 if err=w.Maintain(time.Now());err!=nil{t.Fatal(err)}
 lock,err=b.lock();if err!=nil{t.Fatal(err)}
 n,err=b.liveReservations();lock.Close()
 if err!=nil||n!=0{t.Fatal("reservation retained",n,err)}
 if err=w.Close();err!=nil{t.Fatal(err)}
 if n,err:=s.Handoff(p,1);err!=nil||n!=1{t.Fatal(n,err)}
 q,err:=p.Pending();if err!=nil||len(q)!=1{t.Fatal(q,err)}
 if err=p.Settle(q[0],successReceipt(q[0]));err!=nil{t.Fatal(err)}
 if q,err=p.Pending();err!=nil||len(q)!=0{t.Fatal(q,err)}
}
func TestBudgetedActiveAdmissionFailsBeforeWrite(t *testing.T){
 root,err:=filepath.EvalSymlinks(t.TempDir());if err!=nil{t.Fatal(err)}
 b,err:=OpenVolumeBudget(filepath.Join(root,"budget"),1,^uint64(0)-1);if err!=nil{t.Fatal(err)}
 s,err:=OpenReleaseSpoolWithBudget(filepath.Join(root,"release"),"Gateway","observations","5",1<<20,b);if err!=nil{t.Fatal(err)}
 c:=ActiveConfig{Root:filepath.Join(root,"active"),MaxBytes:1024,MaxRecords:2,RolloverInterval:time.Minute,SyncInterval:time.Second,Budget:b}
 w,err:=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)};defer w.Close()
 if n,err:=w.Write([]byte("{}\n"));n!=0||!errors.Is(err,ErrVolumeCapacity){t.Fatal(n,err)}
 if w.Stats().BatchID!=""{t.Fatal("active identity created before admission")}
}
