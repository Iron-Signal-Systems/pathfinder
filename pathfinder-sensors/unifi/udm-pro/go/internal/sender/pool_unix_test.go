//go:build linux || freebsd || darwin

package sender
import (
 "bytes"
 "errors"
 "encoding/json"
 "os"
 "path/filepath"
 "testing"
)
func TestPoolRestartAndSettlement(t *testing.T){
 root:=filepath.Join(t.TempDir(),"pool")
 d,b,err:=Seal("Gateway","observations","5","stable-1",bytes.Repeat([]byte("{}\n"),100))
 if err!=nil{t.Fatal(err)}
 p,err:=OpenPool(root,1<<20);if err!=nil{t.Fatal(err)}
 if _,err=OpenPool(root,1<<20);err==nil{t.Fatal("second owner admitted")}
 if done,err:=p.Stage(d,b);err!=nil||done{t.Fatal(done,err)}
 if done,err:=p.Stage(d,b);err!=nil||done{t.Fatal(done,err)}
 other,ob,err:=Seal(d.SensorID,d.Stream,d.SchemaVersion,d.BatchID,[]byte("{\"different\":1}\n"))
 if err!=nil{t.Fatal(err)}
 if _,err=p.Stage(other,ob);!errors.Is(err,ErrConflict){t.Fatal("identity conflict",err)}
 if err=p.Close();err!=nil{t.Fatal(err)}
 p,err=OpenPool(root,1<<20);if err!=nil{t.Fatal(err)};defer p.Close()
 pending,err:=p.Pending();if err!=nil||len(pending)!=1||pending[0]!=d{t.Fatal(pending,err)}
 got,err:=p.Load(d);if err!=nil||!bytes.Equal(b,got){t.Fatal("retry bytes",err)}
 r:=Receipt{SensorID:d.SensorID,Stream:d.Stream,BatchID:d.BatchID,SHA256:d.PayloadSHA256,RecordCount:d.RecordCount}
 bad:=r;bad.RecordCount++
 if err=p.Settle(d,bad);!errors.Is(err,ErrReceipt){t.Fatal("bad receipt",err)}
 if _,err=p.Load(d);err!=nil{t.Fatal("bad receipt removed batch",err)}
 if err=p.Settle(d,r);err!=nil{t.Fatal(err)}
 if _,err=p.Load(d);!errors.Is(err,os.ErrNotExist){t.Fatal("settled data remains",err)}
 if done,err:=p.Stage(d,b);err!=nil||!done{t.Fatal("settlement not remembered",done,err)}
 if _,err=p.Stage(other,ob);!errors.Is(err,ErrConflict){t.Fatal("settled identity conflict",err)}
}
func TestPoolCapacityAndInterruptedSettlement(t *testing.T){
 root:=filepath.Join(t.TempDir(),"pool")
 d,b,err:=Seal("Gateway","health","2","stable-2",[]byte("{}\n"));if err!=nil{t.Fatal(err)}
 p,err:=OpenPool(root,poolMetaLimit+1);if err!=nil{t.Fatal(err)}
 if _,err=p.Stage(d,b);!errors.Is(err,ErrPoolCapacity){t.Fatal("capacity not enforced",err)}
 p.Close()
 p,err=OpenPool(root,1<<20);if err!=nil{t.Fatal(err)}
 if _,err=p.Stage(d,b);err!=nil{t.Fatal(err)}
 r:=Receipt{SensorID:d.SensorID,Stream:d.Stream,BatchID:d.BatchID,SHA256:d.PayloadSHA256,RecordCount:d.RecordCount}
 // Simulate interruption after durable ACK but before backlog unlink.
 raw,err:=json.Marshal(settlement{d,r});if err!=nil{t.Fatal(err)}
 if err=p.publish(p.path(batchKey(d),".ack"),raw);err!=nil{t.Fatal(err)}
 p.Close()
 p,err=OpenPool(root,1<<20);if err!=nil{t.Fatal(err)};defer p.Close()
 if got,err:=p.Pending();err!=nil||len(got)!=0{t.Fatal(got,err)}
 if done,err:=p.Stage(d,b);err!=nil||!done{t.Fatal(done,err)}
}
