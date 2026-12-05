package capture

import (
 "bytes"
 "encoding/json"
 "reflect"
 "testing"
 "time"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/observation"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/observationv6"
)
func TestEncoderSelectionAndEvidence(t *testing.T){
 o:=observation.New();o.ObservedAt=time.Unix(1796390400,123).UTC();o.SensorID="Gateway"
 o.Observed.Network.Protocol="udp";o.Observed.Network.Family="ipv4";o.Observed.Transport.DestinationPort=53
 reference,err:=json.Marshal(o);if err!=nil{t.Fatal(err)}
 for _,version:=range []string{"","5","6"}{
  f,err:=observationEncoder(version);if err!=nil{t.Fatal(err)}
  b,err:=f(o);if err!=nil{t.Fatal(err)}
  if version!="6"{if !bytes.Equal(b,reference){t.Fatal("V5 changed")};continue}
  var r observationv6.Record;if err=json.Unmarshal(b,&r);err!=nil{t.Fatal(err)}
  original,err:=observationv6.ToV5(r);if err!=nil||!reflect.DeepEqual(o,original){t.Fatal("evidence changed",err)}
 }
 if _,err=observationEncoder("7");err==nil{t.Fatal("unknown schema allowed")}
}

func TestAppendEncoderReuse(t *testing.T){
 o:=observation.New();o.SensorID="Gateway";o.ObservedAt=time.Unix(1796390400,123).UTC()
 f,err:=observationAppendEncoder("6");if err!=nil{t.Fatal(err)}
 buf:=make([]byte,0,4096)
 for _,proto:=range []string{"tcp","udp","icmp","tcp"}{
  o.Observed.Network.Protocol=proto
  r,err:=observationv6.FromV5(o);if err!=nil{t.Fatal(err)}
  want,err:=json.Marshal(r);if err!=nil{t.Fatal(err)}
  buf,err=f(buf[:0],o);if err!=nil{t.Fatal(err)}
  if !bytes.Equal(buf,want){t.Fatal("reused buffer changed record")}
 }
}
