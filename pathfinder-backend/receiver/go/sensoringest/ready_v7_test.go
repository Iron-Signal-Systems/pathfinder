package sensoringest
import (
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "os"
 "path/filepath"
 "testing"
 "time"
 protocol "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationprotocol"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
 v7 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv7"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
)
func TestReadyV7BulkGate(t *testing.T){
 dir:=filepath.Join(t.TempDir(),"ready");if e:=os.Mkdir(dir,0750);e!=nil{t.Fatal(e)};if e:=os.Chmod(dir,0750);e!=nil{t.Fatal(e)}
 at:=time.Unix(1796500000,123).UTC()
 b:=v6.Record{SchemaVersion:v6.Version,SensorID:"sensor",Kind:"other_l2",Ethernet:v5.Ethernet{EtherType:"lldp"}}
 raw,e:=v7.AppendNative(nil,&b,protocol.FrameProtocols{State:protocol.Complete,LLDP:&protocol.LLDP{State:protocol.Truncated,TLVs:[]protocol.LLDPTLV{}}},at);if e!=nil{t.Fatal(e)}
 raw=append(raw,'\n');h:=sha256.Sum256(raw);sum:=hex.EncodeToString(h[:])
 d:=bulk.Descriptor{SensorID:"sensor",Stream:"observations",SchemaVersion:"7",BatchID:"v7-test",PayloadSHA256:sum,PayloadBytes:len(raw),RecordCount:1,Encoding:"identity",EncodedSHA256:sum,EncodedBytes:len(raw)}
 plan,e:=bulk.BuildPlan(bulk.Manifest{Members:[]bulk.Descriptor{d}},bulk.MaxWireBytes);if e!=nil{t.Fatal(e)}
 s,e:=OpenReadyCustodyV6(dir);if e!=nil{t.Fatal(e)}
 if _,e=s.PreserveBulk(context.Background(),bytes.NewReader(raw),plan);e==nil{t.Fatal("V6 gate accepted V7")}
 key,e:=ReadyKey("sensor",Observations,d.BatchID);if e!=nil{t.Fatal(e)}
 if _,e=ReadReadyReceipt(dir,key);!os.IsNotExist(e){t.Fatal("V6 gate published receipt",e)}
 s,e=OpenReadyCustodyV7(dir);if e!=nil{t.Fatal(e)}
 for i:=0;i<2;i++{
  got,e:=s.PreserveBulk(context.Background(),bytes.NewReader(raw),plan)
  if e!=nil||len(got)!=1||got[0].AlreadyPreserved!=(i==1){t.Fatal(i,got,e)}
 }
 r,body,e:=ReadReady(dir,key);if e!=nil||!bytes.Equal(body,raw)||r.SchemaVersion!="7"||!r.FirstObservedAt.Equal(at)||!r.LastObservedAt.Equal(at){t.Fatal(r,e)}
}
