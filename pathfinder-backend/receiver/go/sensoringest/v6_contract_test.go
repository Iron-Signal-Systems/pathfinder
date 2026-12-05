package sensoringest

import(
 "encoding/json"
 "bytes"
 "errors"
 "testing"
 "time"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
)

func TestSharedV6ContractAndAdmissionFence(t *testing.T){
 original:=v5.New()
 original.SensorID="sensor-a"
 original.ObservedAt=time.Unix(1796390400,123456789).UTC()
 original.Observed.Network.Protocol="tcp"
 original.Observed.Transport.DestinationPort=443
 raw,err:=v6.Encode(original);if err!=nil{t.Fatal(err)}
 r,restored,err:=v6.DecodeCanonical(raw,original.SensorID)
 if err!=nil||r.Kind!="tcp"{t.Fatal(r,err)}
 want,err:=json.Marshal(original);if err!=nil{t.Fatal(err)}
 got,err:=json.Marshal(restored);if err!=nil||!bytes.Equal(got,want){t.Fatal("wire proof changed evidence",err)}
 if _,err=Validate(Observations,raw,original.SensorID);!errors.Is(err,ErrUnsupported){t.Fatal("V6 admitted before projection acceptance",err)}
}
