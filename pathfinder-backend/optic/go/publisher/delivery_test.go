package publisher

import(
 "bytes"
 "context"
 "crypto/ed25519"
 "encoding/json"
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/projection"
)
func TestDeliveryDiscoveryAndRestart(t *testing.T){
 ctx:=context.Background()
 root:=t.TempDir()
 retired:=filepath.Join(root,"retired");if e:=os.Mkdir(retired,0750);e!=nil{t.Fatal(e)}
 r:=RetiredReceipt{Format:"pathfinder-receiver-ready-v1",SensorID:"sensor-a",Stream:"observations",BatchID:"wire-batch",SHA256:strings.Repeat("a",64),RecordCount:2,SchemaVersion:"7",PayloadBytes:100,PreservedAt:time.Now().UTC()}
 key:=keyFor(r)
 raw,e:=json.Marshal(r);if e!=nil{t.Fatal(e)}
 if e=os.WriteFile(filepath.Join(retired,key+".receipt.json"),raw,0440);e!=nil{t.Fatal(e)}
 pub:=ed25519.NewKeyFromSeed(bytes.Repeat([]byte{1},32))
 ack:=ed25519.NewKeyFromSeed(bytes.Repeat([]byte{2},32))
 b:=projection.Binding{Authority:"sor-a",Scope:"optic",Epoch:"00000000-0000-4000-8000-000000000001",PublicKey:pub.Public().(ed25519.PublicKey)}
 sup:=Supervisor{Dir:t.TempDir(),Binding:b,AckKey:ack.Public().(ed25519.PublicKey)}
 if e=sup.Initialize();e!=nil{t.Fatal(e)}
 discover:=&Discovery{Root:retired};defer discover.Close()
 calls:=0
 d:=Delivery{Supervisor:sup,Discovery:discover,AckDir:t.TempDir(),CompletedDir:t.TempDir(),MaxRecords:1,ScanLimit:16,MaxSequence:100,Export:func(_ context.Context,p Proof,q Request)([]byte,error){
  calls++
  if !p.valid||p.receipt.BatchID!=r.BatchID{t.Fatal("incorrect proof")}
  w:=projection.Window{Version:projection.Version,Profile:projection.Profile,Authority:q.Authority,Scope:q.Scope,Epoch:q.Epoch,Sequence:q.Sequence,PreviousSHA256:q.PreviousSHA256,SensorID:"00000000-0000-4000-8000-000000000002",BatchID:"00000000-0000-4000-8000-000000000003",PayloadSHA256:r.SHA256,BatchRecords:r.RecordCount,FirstOrdinal:q.FirstOrdinal}
  id,e:=projection.ObservationID(w.BatchID,q.FirstOrdinal);if e!=nil{return nil,e}
  w.Records=[]projection.Observation{{ID:id,Ordinal:q.FirstOrdinal,ObservedNS:1796570000000000000,Interface:"eth0"}}
  return projection.Sign(w,pub)
 }}
 step:=func(want string){t.Helper();got,e:=d.Step(ctx);if e!=nil||got!=want{t.Fatal(got,want,e)}}
 acknowledge:=func(){t.Helper();raw,e:=ReadPending(sup.Dir);if e!=nil{t.Fatal(e)};v,e:=projection.Verify(raw,b);if e!=nil{t.Fatal(e)};a,e:=projection.AckFor(v);if e!=nil{t.Fatal(e)};signed,e:=projection.SignAck(a,ack);if e!=nil{t.Fatal(e)};if e=PublishAck(d.AckDir,signed);e!=nil{t.Fatal(e)}}
 step("STAGED");step("AWAITING_ACK");if calls!=1{t.Fatal("reexported pending")}
 acknowledge();step("ACKNOWLEDGED");step("STAGED");step("AWAITING_EXACT_ACK");acknowledge();step("ACKNOWLEDGED")
 if e=discover.Close();e!=nil{t.Fatal(e)}
 d.Discovery=&Discovery{Root:retired};defer d.Discovery.Close()
 step("BATCH_COMPLETE");step("DISCOVERY_IDLE");step("DISCOVERY_IDLE")
 c,e:=sup.Load();if e!=nil||c.Cursor.Sequence!=2||c.AcceptedOrdinal!=2||calls!=2{t.Fatal(c,calls,e)}
 done,e:=d.completed(key);if e!=nil||!done{t.Fatal(done,e)}
}
