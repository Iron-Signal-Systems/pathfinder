//go:build linux || freebsd || darwin

package sender

import(
 "bytes"
 "encoding/json"
 "errors"
 "io"
 "os"
 "path/filepath"
 "testing"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
)

// A valid metadata header with corrupt payload must not block opening the
// whole backlog. It MUST still fail on the actual transfer path, and the
// artifact must remain pending. Legacy eager open retains old behavior.
func TestBulkRecoveryDefersPayloadProof(t *testing.T){
 root:=filepath.Join(t.TempDir(),"pool")
 p,err:=OpenPool(root,32<<20);if err!=nil{t.Fatal(err)}
 d,b,err:=Seal("Gateway","observations","6","deferred",bytes.Repeat([]byte("{}\n"),100));if err!=nil{t.Fatal(err)}
 if _,err=p.Stage(d,b);err!=nil{t.Fatal(err)}
 path:=p.path(batchKey(d),".batch")
 if err=p.Close();err!=nil{t.Fatal(err)}
 f,err:=os.OpenFile(path,os.O_WRONLY,0);if err!=nil{t.Fatal(err)}
 info,err:=f.Stat();if err!=nil{f.Close();t.Fatal(err)}
 if _,err=f.WriteAt([]byte{b[len(b)-1]^1},info.Size()-1);err!=nil{f.Close();t.Fatal(err)}
 if err=f.Close();err!=nil{t.Fatal(err)}
 if old,e:=OpenPool(root,32<<20);e==nil{old.Close();t.Fatal("legacy eager open accepted corruption")}
 p,err=OpenBulkPoolWithBudget(root,32<<20,nil,"Gateway");if err!=nil{t.Fatal("bulk metadata open",err)}
 defer p.Close()
 headers,err:=p.pendingHeaders();if err!=nil||len(headers)!=1||headers[0].d!=d{t.Fatal(headers,err)}
 plan,err:=selectBulkPlan(headers,bulk.MaxWireBytes);if err!=nil{t.Fatal(err)}
 if _,err=bulk.Write(io.Discard,plan.Manifest,bulk.MaxWireBytes,p.openBulkMember);err==nil{t.Fatal("corrupt payload streamed successfully")}
 if _,err=os.Stat(path);err!=nil{t.Fatal("pending artifact removed",err)}
 if _,err=os.Stat(p.path(batchKey(d),".ack"));!errors.Is(err,os.ErrNotExist){t.Fatal("unexpected ACK",err)}
}

// Simulate a crash after ACK publication and before local unlink. Preserve
// pending siblings; reconcile exactly the acknowledged member, using
// cached receipt/header indexes and the original capacity reserve.
func TestBulkRecoveryReconcilesDurableACK(t *testing.T){
 root:=filepath.Join(t.TempDir(),"pool")
 p,err:=OpenPool(root,32<<20);if err!=nil{t.Fatal(err)}
 var ds []Descriptor
 for _,id:=range []string{"settled","pending"}{
  d,b,e:=Seal("Gateway","observations","6",id,bytes.Repeat([]byte("{}\n"),100));if e!=nil{t.Fatal(e)}
  if _,e=p.Stage(d,b);e!=nil{t.Fatal(e)}
  ds=append(ds,d)
 }
 d:=ds[0]
 r:=Receipt{SensorID:d.SensorID,Stream:d.Stream,BatchID:d.BatchID,SHA256:d.PayloadSHA256,RecordCount:d.RecordCount}
 raw,err:=json.Marshal(settlement{d,r});if err!=nil{t.Fatal(err)}
 if err=p.publish(p.path(batchKey(d),".ack"),raw);err!=nil{t.Fatal(err)}
 if err=p.Close();err!=nil{t.Fatal(err)}
 p,err=OpenBulkPoolWithBudget(root,32<<20,nil,"Gateway");if err!=nil{t.Fatal(err)}
 defer p.Close()
 h,err:=p.pendingHeaders();if err!=nil||len(h)!=1||h[0].d!=ds[1]{t.Fatal(h,err)}
 if _,err=os.Stat(p.path(batchKey(d),".batch"));!errors.Is(err,os.ErrNotExist){t.Fatal("settled batch still exists",err)}
 if a,err:=p.receipt(batchKey(d));err!=nil||a.Descriptor!=d{t.Fatal(a,err)}
 info,err:=os.Stat(p.path(batchKey(ds[1]),".batch"));if err!=nil{t.Fatal(err)}
 expected:=info.Size()+poolMetaLimit+int64(len(raw))
 if got,err:=p.used();err!=nil||got!=expected{t.Fatal("accounting mismatch",got,expected,err)}
 if !p.headersValid||!p.receiptsValid||!p.accountingValid{t.Fatal("missing recovery indexes")}
}

func TestBulkRecoveryRejectsConflictingACKBeforeCleanup(t *testing.T){
 root:=filepath.Join(t.TempDir(),"pool")
 p,err:=OpenPool(root,32<<20);if err!=nil{t.Fatal(err)}
 d,b,err:=Seal("Gateway","observations","6","conflict",[]byte("{}\n"));if err!=nil{t.Fatal(err)}
 if _,err=p.Stage(d,b);err!=nil{t.Fatal(err)}
 other,_,err:=Seal("Gateway","observations","6","conflict",[]byte("{\"different\":1}\n"));if err!=nil{t.Fatal(err)}
 r:=Receipt{SensorID:other.SensorID,Stream:other.Stream,BatchID:other.BatchID,SHA256:other.PayloadSHA256,RecordCount:other.RecordCount}
 raw,err:=json.Marshal(settlement{other,r});if err!=nil{t.Fatal(err)}
 if err=p.publish(p.path(batchKey(d),".ack"),raw);err!=nil{t.Fatal(err)}
 path:=p.path(batchKey(d),".batch")
 if err=p.Close();err!=nil{t.Fatal(err)}
 if q,e:=OpenBulkPoolWithBudget(root,32<<20,nil,"Gateway");!errors.Is(e,ErrConflict){if q!=nil{q.Close()};t.Fatal("conflict accepted",e)}
 if _,err=os.Stat(path);err!=nil{t.Fatal("conflicting evidence removed",err)}
 if q,e:=OpenBulkPoolWithBudget(root,32<<20,nil,"Other");!errors.Is(e,ErrConflict){if q!=nil{q.Close()};t.Fatal("foreign identity accepted",e)}
 if _,err=os.Stat(path);err!=nil{t.Fatal("foreign evidence removed",err)}
}
