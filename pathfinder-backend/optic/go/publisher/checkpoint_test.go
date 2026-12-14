package publisher

import (
 "bytes"
 "crypto/ed25519"
 "errors"
 "os"
 "path/filepath"
 "strings"
 "testing"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/projection"
)

func TestDurableAcknowledgmentAndRecovery(t *testing.T){
 pub:=ed25519.NewKeyFromSeed(bytes.Repeat([]byte{31},32))
 ack:=ed25519.NewKeyFromSeed(bytes.Repeat([]byte{32},32))
 b:=projection.Binding{Authority:"sor-a",Scope:"c220-optic",Epoch:"00000000-0000-4000-8000-000000000001",PublicKey:pub.Public().(ed25519.PublicKey)}
 s:=Supervisor{Dir:t.TempDir(),Binding:b,AckKey:ack.Public().(ed25519.PublicKey)}
 if _,e:=s.Load();!errors.Is(e,os.ErrNotExist){t.Fatal("missing checkpoint did not fail closed",e)}
 if e:=s.Initialize();e!=nil{t.Fatal(e)}
 if e:=s.Initialize();e==nil{t.Fatal("checkpoint overwritten")}
 c,e:=s.Load();if e!=nil||c.Cursor!=projection.InitialCursor(){t.Fatal(c,e)}
 w:=projection.Window{Version:projection.Version,Profile:projection.Profile,Authority:b.Authority,Scope:b.Scope,Epoch:b.Epoch,Sequence:1,PreviousSHA256:c.Cursor.SHA256,SensorID:"00000000-0000-4000-8000-000000000002",BatchID:"00000000-0000-4000-8000-000000000003",PayloadSHA256:strings.Repeat("a",64),BatchRecords:3,FirstOrdinal:1}
 makeWindow:=func(w projection.Window,n int)([]byte,projection.Verified){
  t.Helper()
  w.Records=nil
  for i:=0;i<n;i++{ord:=w.FirstOrdinal+int64(i);id,e:=projection.ObservationID(w.BatchID,ord);if e!=nil{t.Fatal(e)};w.Records=append(w.Records,projection.Observation{ID:id,Ordinal:ord,ObservedNS:1796570000000000000,Interface:"eth0"})}
  raw,e:=projection.Sign(w,pub);if e!=nil{t.Fatal(e)}
  v,e:=projection.Verify(raw,b);if e!=nil{t.Fatal(e)}
  return raw,v
 }
 makeAck:=func(v projection.Verified,key ed25519.PrivateKey)[]byte{
  t.Helper()
  a,e:=projection.AckFor(v);if e!=nil{t.Fatal(e)}
  raw,e:=projection.SignAck(a,key);if e!=nil{t.Fatal(e)}
  return raw
 }
 raw1,v1:=makeWindow(w,1)
 if e=s.Stage(raw1);e!=nil{t.Fatal(e)}
 if e=s.Stage(raw1);e!=nil{t.Fatal("stage replay",e)}
 if got,e:=s.Load();e!=nil||got!=c{t.Fatal("stage advanced cursor",got,e)}
 if e=s.Acknowledge(makeAck(v1,pub));e==nil{t.Fatal("publisher key accepted as acknowledgment")}
 good1:=makeAck(v1,ack)
 if e=s.Acknowledge(bytes.Replace(good1,[]byte("sor-a"),[]byte("sor-b"),1));e==nil{t.Fatal("tampered ack accepted")}
 ackDir:=t.TempDir()
 if e=PublishAck(ackDir,good1);e!=nil{t.Fatal(e)}
 persisted,e:=ReadAck(ackDir);if e!=nil||!bytes.Equal(good1,persisted){t.Fatal(e)}
 if e=s.Acknowledge(persisted);e!=nil{t.Fatal(e)}
 c,e=s.Load();if e!=nil||c.Cursor.Sequence!=1||c.AcceptedOrdinal!=1{t.Fatal(c,e)}
 if _,e=ReadPending(s.Dir);!errors.Is(e,os.ErrNotExist){t.Fatal("pending not retired",e)}
 w.Sequence=2;w.PreviousSHA256=c.Cursor.SHA256;w.FirstOrdinal=3
 gap,_:=makeWindow(w,1)
 if e=s.Stage(gap);e==nil{t.Fatal("batch ordinal gap accepted")}
 changed:=w;changed.BatchID="00000000-0000-4000-8000-000000000004";changed.FirstOrdinal=1
 other,_:=makeWindow(changed,1)
 if e=s.Stage(other);e==nil{t.Fatal("unfinished original skipped")}
 w.FirstOrdinal=2
 raw2,v2:=makeWindow(w,2)
 if e=s.Stage(raw2);e!=nil{t.Fatal(e)}
 if e=s.Acknowledge(good1);e==nil{t.Fatal("old acknowledgment accepted")}
 // Simulate power loss after durable checkpoint replacement but before
 // pending unlink. Restart must not advance twice or require a new window.
 next,replay,e:=advance(c,v2);if e!=nil||replay{t.Fatal(next,replay,e)}
 if e=s.save(next);e!=nil{t.Fatal(e)}
 restarted:=Supervisor{Dir:s.Dir,Binding:s.Binding,AckKey:s.AckKey}
 if e=restarted.Acknowledge(makeAck(v2,ack));e!=nil{t.Fatal("restart reconciliation",e)}
 final,e:=restarted.Load();if e!=nil||final!=next||final.Cursor.Sequence!=2||final.AcceptedOrdinal!=3{t.Fatal(final,e)}
 if _,e=ReadPending(s.Dir);!errors.Is(e,os.ErrNotExist){t.Fatal("restart did not retire pending",e)}
 if e=restarted.Stage(raw2);e==nil{t.Fatal("already checkpointed window restaged")}
 wrong:=restarted;wrong.AckKey=pub.Public().(ed25519.PublicKey)
 if _,e=wrong.Load();e==nil{t.Fatal("changed acknowledgment binding accepted")}
 if e=os.Remove(filepath.Join(s.Dir,stateName));e!=nil{t.Fatal(e)}
 if _,e=restarted.Load();!errors.Is(e,os.ErrNotExist){t.Fatal("missing active checkpoint silently reset",e)}
}
