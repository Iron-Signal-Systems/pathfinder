package pgjournal

import(
 "bytes"
 "context"
 "crypto/ed25519"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/projection"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/publisher"
)

// Exercise the real source SQL exporter, durable delivery supervisor, OPTIC
// SQL acceptance and independent acknowledgment key as one pipeline.
func TestPublisherEndToEndSocketIntegration(t *testing.T){
 dir:=os.Getenv("OPTIC_TEST_PUBLISHER_SOCKET");if dir==""{t.Skip("requires disposable source and OPTIC databases")}
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 seed,e:=hex.DecodeString("9d61b19deffd5a60ba844af492ec2cc44449c5697b326919703bac031cae7f60");if e!=nil{t.Fatal(e)}
 key:=ed25519.NewKeyFromSeed(seed)
 ack:=ed25519.NewKeyFromSeed(bytes.Repeat([]byte{7},32))
 b:=ProjectionBinding{"publisher-e2e","ci-optic","00000000-0000-4000-8000-000000000027"}
 root:=t.TempDir()
 mkdir:=func(name string)string{t.Helper();p:=filepath.Join(root,name);if e:=os.Mkdir(p,0750);e!=nil{t.Fatal(e)};return p}
 retired,pending,acks,completed:=mkdir("retired"),mkdir("pending"),mkdir("acks"),mkdir("completed")
 cfg:=publisher.ServiceConfig{Version:1,Authority:b.Authority,Scope:b.Scope,Epoch:b.Epoch,Database:"pathfinder_publisher_ci",SocketDir:dir,SocketPort:5432,SeedFile:filepath.Join(root,"seed"),AckPublicKey:hex.EncodeToString(ack.Public().(ed25519.PublicKey)),RetiredDir:retired,PendingDir:pending,AckDir:acks,CompletedDir:completed,MaxRecords:1,ScanLimit:16,MaxSequence:100,PollSeconds:1,TimeoutSeconds:5}
 source,e:=cfg.ConnectService(ctx);if e!=nil{t.Fatal(e)};defer source.Close()
 optic,e:=connectRevision(ctx,dir,5432,1,5*time.Second,27);if e!=nil{t.Fatal(e)};defer optic.Close()
 exporter:=publisher.Exporter{DB:source,DatabaseName:cfg.Database,Role:publisher.LoginName,Key:key}
 sup:=publisher.Supervisor{Dir:pending,Binding:projection.Binding{Authority:b.Authority,Scope:b.Scope,Epoch:b.Epoch,PublicKey:key.Public().(ed25519.PublicKey)},AckKey:ack.Public().(ed25519.PublicKey)}
 if e=sup.Initialize();e!=nil{t.Fatal(e)}
 for _,schema:=range []string{"6","7"}{
  r:=publisher.RetiredReceipt{Format:"pathfinder-receiver-ready-v1",SensorID:"sensor-ci",Stream:"observations",BatchID:"wire-"+schema,SchemaVersion:schema,SHA256:strings.Repeat("a",64),RecordCount:2,PayloadBytes:100,PreservedAt:time.Date(2026,12,6,12,0,0,map[string]int{"6":84956207,"7":84956707}[schema],time.UTC)}
  id:=sha256.Sum256([]byte("pathfinder-receiver-ready-v1\x00"+r.SensorID+"\x00"+r.Stream+"\x00"+r.BatchID))
  raw,e:=json.Marshal(r);if e!=nil{t.Fatal(e)}
  if e=os.WriteFile(filepath.Join(retired,hex.EncodeToString(id[:])+".receipt.json"),raw,0440);e!=nil{t.Fatal(e)}
 }
 d:=publisher.Delivery{Supervisor:sup,Discovery:&publisher.Discovery{Root:retired},AckDir:acks,CompletedDir:completed,MaxRecords:1,ScanLimit:16,MaxSequence:100,Export:exporter.Window}
 defer func(){d.Discovery.Close()}()
 j:=ProjectionJournal{DB:optic}
 step:=func(want string){t.Helper();got,e:=d.Step(ctx);if e!=nil||got!=want{t.Fatal("delivery",got,want,e)}}
 restart:=func(){t.Helper();if e:=d.Discovery.Close();e!=nil{t.Fatal(e)};d.Discovery=&publisher.Discovery{Root:retired}}
 for seq:=int64(1);seq<=4;seq++{
  step("STAGED")
  if seq==1{step("AWAITING_ACK")}else{step("AWAITING_EXACT_ACK")}
  cp,e:=sup.Load();if e!=nil||cp.Cursor.Sequence!=seq-1{t.Fatal("advanced before acknowledgment",cp,e)}
  // Commit without emitting acknowledgment, then simulate receiver restart.
  first,e:=j.AcceptPending(ctx,b,pending);if e!=nil||first.Replayed||first.Sequence!=seq||first.RecordCount!=1{t.Fatal("initial accept",first,e)}
  if seq==1{step("AWAITING_ACK")}else{step("AWAITING_EXACT_ACK")}
  restart()
  // Replay must regenerate only the exact committed receipt.
  receipt,did,e:=j.StepPending(ctx,b,pending,acks,ack);if e!=nil||!did||!receipt.Replayed||receipt.Sequence!=seq{t.Fatal("ack recovery",receipt,did,e)}
  receipt,did,e=j.StepPending(ctx,b,pending,acks,ack);if e!=nil||did||!receipt.Replayed{t.Fatal("ack rewrite",receipt,did,e)}
  step("ACKNOWLEDGED")
  if _,e=publisher.ReadPending(pending);!errors.Is(e,os.ErrNotExist){t.Fatal("pending not retired",e)}
  cp,e=sup.Load();if e!=nil||cp.Cursor.Sequence!=seq||cp.AcceptedOrdinal!=(seq-1)%2+1{t.Fatal("checkpoint",cp,e)}
  if seq%2==0{restart();step("BATCH_COMPLETE")}
 }
 restart();step("DISCOVERY_IDLE")
 entries,e:=os.ReadDir(completed);if e!=nil||len(entries)!=2{t.Fatal("completed source receipts",entries,e)}
 t.Log("OPTIC publisher real SQL export, lost acknowledgment recovery, exact signed replay, restart and four contiguous windows: PASS")
}
