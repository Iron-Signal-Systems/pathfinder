package sensoringest
import("errors";"testing";"time"
 protocol "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationprotocol"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
 v7 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv7"
)
func TestCandidateV7IsNotLiveAdmission(t *testing.T){
 b:=v6.Record{SchemaVersion:v6.Version,SensorID:"sensor",Kind:"other_l2",Ethernet:v5.Ethernet{EtherType:"lldp"}}
 raw,err:=v7.AppendNative(nil,&b,protocol.FrameProtocols{State:protocol.Complete,LLDP:&protocol.LLDP{State:protocol.Truncated,TLVs:[]protocol.LLDPTLV{}}},time.Unix(1796500000,123))
 if err!=nil{t.Fatal(err)}
 r,err:=ValidateV7Observation(raw,"sensor");if err!=nil||r.SchemaVersion!="7"{t.Fatal(r,err)}
 if _,err=ValidateV7Observation(raw,"other");!errors.Is(err,ErrSensorMismatch){t.Fatal(err)}
 if _,err=Validate(Observations,raw,"sensor");!errors.Is(err,ErrUnsupported){t.Fatal(err)}
 if _,err=ValidateV6Observation(raw,"sensor");err==nil{t.Fatal("V6 admitted V7")}
}
