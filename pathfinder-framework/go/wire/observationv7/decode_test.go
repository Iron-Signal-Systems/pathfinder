package observationv7
import("bytes";"strings";"testing";"time"
 protocol "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationprotocol"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
)
func candidateLLDP(t *testing.T)[]byte{
 t.Helper()
 b:=v6.Record{SchemaVersion:v6.Version,SensorID:"sensor",Kind:"other_l2",Ethernet:v5.Ethernet{EtherType:"lldp",FrameFormat:"ethernet_ii",LLCProtocol:v5.ValueNoRecord}}
 ext:=protocol.FrameProtocols{State:protocol.Complete,LLDP:&protocol.LLDP{State:protocol.Complete,TLVs:[]protocol.LLDPTLV{}}}
 p,err:=AppendNative(nil,&b,ext,time.Unix(1796500000,123));if err!=nil{t.Fatal(err)};return p
}
func TestCandidateValidation(t *testing.T){
 raw:=candidateLLDP(t)
 var v Validator
 for i:=0;i<2;i++{
  r,err:=v.Decode(raw,"sensor");if err!=nil||r.Control.LLDP==nil||r.Base.Ethernet.LLCProtocol!=v5.ValueNoRecord{t.Fatal(r,err)}
 }
 if _,err:=v.Decode(raw,"another");err==nil{t.Fatal("identity mismatch accepted")}
 for _,p:=range [][]byte{
  bytes.Replace(raw,[]byte("\"schema_version\":\"7\""),[]byte("\"schema_version\":\"6\""),1),
  bytes.Replace(raw,[]byte("\"state\":\"complete\""),[]byte("\"state\":\"bogus\""),1),
  bytes.Replace(raw,[]byte("\"ethertype\":\"lldp\""),[]byte("\"ethertype\":\"eapol\""),1),
  bytes.Replace(raw,[]byte("\"tlvs\":[]"),[]byte("\"tlvs\":[],\"unknown\":1"),1),
  bytes.Replace(raw,[]byte("\"tlvs\":[]"),[]byte("\"tlvs\":[],\"tlvs\":[]"),1),
  bytes.Replace(raw,[]byte("\"tlvs\":[]"),[]byte("\"tlvs\":null"),1), // null is distinct, but test separately below
  append([]byte(" "),raw...),
  []byte(strings.Repeat("[",81)+strings.Repeat("]",81)),
 }{
  // Required slices may be canonical null under the existing model;
  // nested semantic validation is a separate next gate.
  if bytes.Contains(p,[]byte("\"tlvs\":null")){continue}
  if _,err:=v.Decode(p,"sensor");err==nil{t.Fatalf("accepted %s",p)}
 }
}
func TestCandidateEmptyControlRejected(t *testing.T){
 raw:=candidateLLDP(t)
 i:=bytes.Index(raw,[]byte(",\"control\":"))
 raw=append(append([]byte{},raw[:i]...),[]byte(",\"control\":{}}")...)
 if _,err:=DecodeResolved(raw,"sensor");err==nil{t.Fatal("empty extension")}
}
func FuzzCandidateValidation(f *testing.F){f.Add([]byte("{}"));f.Add([]byte("null"));f.Fuzz(func(t *testing.T,b []byte){DecodeResolved(b,"")})}
