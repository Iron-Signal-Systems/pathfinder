package observationv7
import("bytes";"encoding/json";"testing";"time"
 protocol "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationprotocol"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
)
func TestCandidateCanonical(t *testing.T){
 for _,ext:=range []protocol.FrameProtocols{{State:protocol.Complete},{State:protocol.Truncated},{State:protocol.Complete,LLDP:&protocol.LLDP{State:protocol.Complete,TLVs:[]protocol.LLDPTLV{}}}}{
  b:=v6.Record{SchemaVersion:v6.Version,SensorID:"sensor",Kind:"other_l2"}
  at:=time.Unix(1796500000,123)
  got,err:=AppendNative([]byte("prefix"),&b,ext,at);if err!=nil{t.Fatal(err)}
  b.SchemaVersion=Version
  want,err:=json.Marshal(Record{Record:b,Control:protocol.ControlFromFrame(ext)});if err!=nil{t.Fatal(err)}
  if !bytes.Equal(got[6:],want){t.Fatalf("want %s got %s",want,got[6:])}
  if ext.State==protocol.Complete&&ext.LLDP==nil&&bytes.Contains(got,[]byte("\"control\"")){t.Fatal("empty control")}
 }
}
