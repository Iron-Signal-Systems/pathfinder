package observationv6

import(
 "bytes"
 "encoding/json"
 "reflect"
 "strings"
 "testing"
)
func TestDecodeCanonicalWireBoundary(t *testing.T){
 o:=fixture();o.Observed.Network.Protocol="tcp"
 o.Observed.Transport.SourcePort=49152;o.Observed.Transport.DestinationPort=443
 raw,err:=Encode(o);if err!=nil{t.Fatal(err)}
 r,restored,err:=DecodeCanonical(raw,o.SensorID)
 if err!=nil||r.Kind!="tcp"||!reflect.DeepEqual(o,restored){t.Fatal(r,err)}
 var pretty bytes.Buffer
 if err=json.Indent(&pretty,raw,"","  ");err!=nil{t.Fatal(err)}
 if _,_,err=DecodeCanonical(pretty.Bytes(),o.SensorID);err!=nil{t.Fatal(err)}
 if _,_,err=DecodeCanonical(raw,"different");err==nil{t.Fatal("identity mismatch accepted")}
 wire:=string(raw)
 for name,bad:=range map[string]string{
  "empty":"", "null":"null","array":"[]",
  "version":strings.Replace(wire,`"schema_version":"6"`,`"schema_version":"5"`,1),
  "unknown":strings.Replace(wire,`"sensor_id":`,`"unknown":0,"sensor_id":`,1),
  "duplicate":strings.Replace(wire,`"sensor_id":`,`"sensor_id":"Gateway","sensor_id":`,1),
  "missing_timestamp":strings.Replace(wire,`"timestamp_ns":1796390400123456789,`,"",1),
  "null_timestamp":strings.Replace(wire,`"timestamp_ns":1796390400123456789`,`"timestamp_ns":null`,1),
  "invalid_kind":strings.Replace(wire,`"kind":"tcp"`,`"kind":"udp"`,1),
  "missing_tcp":strings.Replace(wire,`"tcp":{` ,`"unexpected_tcp":{`,1),
  "unknown_nested":strings.Replace(wire,`"src_port":49152`,`"src_port":49152,"extra":0`,1),
  "invalid_sensor":strings.Replace(wire,`"sensor_id":"Gateway"`,`"sensor_id":""`,1),
  "noncanonical_order":strings.Replace(wire,`"schema_version":"6","kind":"tcp"`,`"kind":"tcp","schema_version":"6"`,1),
  "trailing":wire+"{}",
 }{
  t.Run(name,func(t *testing.T){
   if bad==wire{t.Fatal("mutation fixture did not change")}
   if _,_,err:=DecodeCanonical([]byte(bad),"");err==nil{t.Fatal("invalid wire accepted")}
  })
 }
 if _,_,err=DecodeCanonical(make([]byte,MaxArchiveRecordBytes+1),"");err==nil{t.Fatal("oversized wire accepted")}
}
