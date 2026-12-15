//go:build linux || freebsd || darwin

package sender

import (
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "io"
 "os"
 "path/filepath"
 "testing"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
)

func containerTestResponse(c DurableContainer)bulk.Response{
 r:=bulk.Response{Status:"preserved",ManifestSHA256:c.Plan.ID}
 for _,d:=range c.Plan.Manifest.Members{r.Receipts=append(r.Receipts,bulk.Receipt{SensorID:d.SensorID,Stream:d.Stream,BatchID:d.BatchID,SHA256:d.PayloadSHA256,RecordCount:d.RecordCount})}
 return r
}

func TestContainerPoolRolloverSettlementReopen(t *testing.T){
 base:=t.TempDir();root:=filepath.Join(base,"pool")
 p,e:=OpenContainerPool(root,64<<20,8<<20,nil,"Gateway");if e!=nil{t.Fatal(e)}
 defer func(){if p!=nil{p.Close()}}()
 if q,e:=OpenContainerPool(root,64<<20,8<<20,nil,"Gateway");e==nil{q.Close();t.Fatal("second owner admitted")}
 s,e:=OpenReleaseSpool(filepath.Join(base,"release"),"Gateway","observations","6",32<<20);if e!=nil{t.Fatal(e)}
 raw:=bytes.Repeat([]byte("{}\n"),100)
 r,e:=s.Publish("a",raw);if e!=nil{t.Fatal(e)}
 if _,e=s.Publish("b",raw);e!=nil{t.Fatal(e)}
 if n,e:=s.HandoffContainer(context.Background(),root,8<<20,10,p);e!=nil||n!=2{t.Fatal(n,e)}
 pending,e:=p.PendingContainers();if e!=nil||len(pending)!=1{t.Fatal(pending,e)}
 c:=pending[0]
 if p.used!=containerCharge(c){t.Fatal("accounting",p.used)}
 if e=p.Close();e!=nil{t.Fatal(e)};p=nil
 p,e=OpenContainerPool(root,64<<20,8<<20,nil,"Gateway");if e!=nil{t.Fatal(e)}
 if found,e:=p.Existing(r);e!=nil||!found{t.Fatal(found,e)}
 response:=containerTestResponse(c)
 bad:=containerTestResponse(c);bad.Receipts[0].RecordCount++
 if e=p.Settle(c,bad);!errors.Is(e,ErrReceipt){t.Fatal(e)}
 if _,e=os.Stat(c.Path);e!=nil{t.Fatal("bad receipt removed container",e)}
 if e=p.Settle(c,response);e!=nil{t.Fatal(e)}
 if _,e=os.Stat(c.Path);!errors.Is(e,os.ErrNotExist){t.Fatal("settled body remains",e)}
 if e=p.Close();e!=nil{t.Fatal(e)};p=nil
 p,e=OpenContainerPool(root,64<<20,8<<20,nil,"Gateway");if e!=nil{t.Fatal(e)}
 if got,e:=p.PendingContainers();e!=nil||len(got)!=0{t.Fatal(got,e)}
 if found,e:=p.Existing(r);e!=nil||!found{t.Fatal(found,e)}
 entries,e:=os.ReadDir(root);if e!=nil||len(entries)!=2{t.Fatal(entries,e)}
}

func TestContainerPoolRecoveryAfterACKBeforeUnlink(t *testing.T){
 root:=filepath.Join(t.TempDir(),"pool")
 p,e:=OpenContainerPool(root,64<<20,8<<20,nil,"Gateway");if e!=nil{t.Fatal(e)}
 d,b,e:=Seal("Gateway","observations","6","crash",[]byte("{}\n"));if e!=nil{t.Fatal(e)}
 c,e:=p.Publish(bulk.Manifest{Members:[]bulk.Descriptor{bulk.Descriptor(d)}},func(bulk.Descriptor)(io.ReadCloser,error){return io.NopCloser(bytes.NewReader(b)),nil});if e!=nil{t.Fatal(e)}
 a:=containerACK{Manifest:c.Plan.Manifest,Response:containerTestResponse(c)}
 raw,e:=json.Marshal(a);if e!=nil{t.Fatal(e)}
 if e=(&Pool{root:root}).publish(p.ackPath(c.Plan.ID),raw);e!=nil{t.Fatal(e)}
 if e=p.Close();e!=nil{t.Fatal(e)}
 p,e=OpenContainerPool(root,64<<20,8<<20,nil,"Gateway");if e!=nil{t.Fatal(e)}
 defer p.Close()
 if _,e=os.Stat(c.Path);!errors.Is(e,os.ErrNotExist){t.Fatal("ACK recovery failed",e)}
 if p.used!=int64(len(raw)){t.Fatal("ACK accounting",p.used)}
 if found,e:=p.Existing(Release{SensorID:d.SensorID,Stream:d.Stream,SchemaVersion:d.SchemaVersion,BatchID:d.BatchID,PayloadSHA256:d.PayloadSHA256,PayloadBytes:d.PayloadBytes,RecordCount:d.RecordCount});e!=nil||!found{t.Fatal(found,e)}
}

func TestContainerPoolCapacityAndLegacyFence(t *testing.T){
 root:=filepath.Join(t.TempDir(),"pool")
 p,e:=OpenContainerPool(root,containerACKLimit+1,8<<20,nil,"Gateway");if e!=nil{t.Fatal(e)}
 d,b,e:=Seal("Gateway","observations","6","cap",[]byte("{}\n"));if e!=nil{t.Fatal(e)}
 plan,e:=bulk.BuildPlan(bulk.Manifest{Members:[]bulk.Descriptor{bulk.Descriptor(d)}},8<<20);if e!=nil{t.Fatal(e)}
 // Force a one-byte admission shortfall against the exact reservation.
 p.limit=plan.WireBytes+containerACKReserve(plan)-1
 if _,e=p.Publish(plan.Manifest,func(bulk.Descriptor)(io.ReadCloser,error){return io.NopCloser(bytes.NewReader(b)),nil});!errors.Is(e,ErrPoolCapacity){t.Fatal(e)}
 if e=p.Close();e!=nil{t.Fatal(e)}
 legacy,e:=OpenPool(root,32<<20);if e!=nil{t.Fatal(e)}
 if _,e=legacy.Stage(d,b);e!=nil{t.Fatal(e)}
 if e=legacy.Close();e!=nil{t.Fatal(e)}
 if q,e:=OpenContainerPool(root,64<<20,8<<20,nil,"Gateway");e==nil{q.Close();t.Fatal("legacy format silently adopted")}
 if _,e=os.Stat(filepath.Join(root,batchKey(d)+".batch"));e!=nil{t.Fatal("legacy custody removed",e)}
}

func TestContainerACKReserveExactAndReopen(t *testing.T){
 root:=filepath.Join(t.TempDir(),"pool")
 p,e:=OpenContainerPool(root,64<<20,8<<20,nil,"Gateway");if e!=nil{t.Fatal(e)}
 d,b,e:=Seal("Gateway","observations","6","small",[]byte("{}\n"));if e!=nil{t.Fatal(e)}
 c,e:=p.Publish(bulk.Manifest{Members:[]bulk.Descriptor{bulk.Descriptor(d)}},func(bulk.Descriptor)(io.ReadCloser,error){return io.NopCloser(bytes.NewReader(b)),nil});if e!=nil{t.Fatal(e)}
 want:=containerCharge(c)
 if want>=4096||p.used!=want{t.Fatal("small container overcharged",want,p.used)}
 ack:=containerACK{Manifest:c.Plan.Manifest,Response:containerTestResponse(c)}
 raw,e:=json.Marshal(ack);if e!=nil||int64(len(raw))!=containerACKReserve(c.Plan){t.Fatal("exact maximum ACK",len(raw),e)}
 ack.Response.Receipts[0].AlreadyPreserved=true
 raw,e=json.Marshal(ack);if e!=nil||int64(len(raw))>containerACKReserve(c.Plan){t.Fatal("replay ACK exceeds reserve",e)}
 if e=p.Close();e!=nil{t.Fatal(e)}
 p,e=OpenContainerPool(root,64<<20,8<<20,nil,"Gateway");if e!=nil{t.Fatal(e)}
 defer p.Close()
 if p.used!=want{t.Fatal("reopen charge changed",p.used,want)}
 if e=p.Settle(c,ack.Response);e!=nil{t.Fatal(e)}
 if p.used!=int64(len(raw)){t.Fatal("settlement accounting",p.used,len(raw))}
}
