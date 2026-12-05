package sensorc1

import(
 "bytes"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "testing"
 "time"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
)
func TestNativeV6Preparation(t *testing.T){
 in:=inputFor(sensoringest.Observations)
 o:=v5.New();o.SensorID=in.SensorID;o.ObservedAt=time.Unix(1796390400,123456789).UTC()
 o.Observed.Network.Protocol="udp"
 o.Observed.DNS.Questions=[]v5.DNSQuestion{{Name:"example.org",Type:"A"}}
 raw,err:=v6.Encode(o);if err!=nil{t.Fatal(err)}
 in.SchemaVersion="6";in.Payload=append(append([]byte{},raw...),'\n')
 digest:=sha256.Sum256(in.Payload)
 got,err:=prepareWithVerifiedDigest(in,true,hex.EncodeToString(digest[:]));if err!=nil{t.Fatal(err)}
 if got.SchemaVersion!="6"||got.Evidence.Count!=1||got.PayloadSHA256!=hex.EncodeToString(digest[:]){t.Fatal(got)}
 table:=got.Evidence.Tables["sensor_observation"]
 cell:=table.NativeRows[0][len(table.Names)-1].(json.RawMessage)
 if !bytes.Equal(cell,raw)||&cell[0]!=&in.Payload[0]{t.Fatal("compact raw bytes or ownership changed")}
 if got.Evidence.Tables["sensor_dns_question"].RowCount()!=1{t.Fatal("DNS child missing")}
 if _,err=Prepare(in);err==nil{t.Fatal("legacy serialized admission opened")}
 wrong:=in;wrong.SchemaVersion="5"
 if _,err=prepare(wrong,true);err==nil{t.Fatal("V6 accepted in V5 envelope")}
 wrong=in;wrong.Payload=inputFor(sensoringest.Observations).Payload
 if _,err=prepare(wrong,true);err==nil{t.Fatal("V5 accepted in V6 envelope")}
}
