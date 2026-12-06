package observationv7
import("bytes";"reflect";"testing";"time"
 protocol "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationprotocol"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
)
func plainFixtures(t testing.TB)[][]byte{
 t.Helper()
 var out [][]byte
 for _,ext:=range []protocol.FrameProtocols{{State:protocol.Complete},{State:protocol.Complete,VLANs:[]protocol.VLANTag{{TPID:0x8100,TCI:0}}},{State:protocol.Complete,LLDP:&protocol.LLDP{State:protocol.Truncated,TLVs:[]protocol.LLDPTLV{}}}}{
  b:=v6.Record{SchemaVersion:v6.Version,Kind:"other_l2",SensorID:"sensor",Ethernet:v5.Ethernet{EtherType:"lldp",FrameFormat:"ethernet_ii",LLCProtocol:v5.ValueNoRecord}}
  raw,err:=AppendNative(nil,&b,ext,time.Unix(1796500000,123));if err!=nil{t.Fatal(err)}
  out=append(out,raw)
 }
 return out
}
func TestPlainCandidateParity(t *testing.T){
 var v Validator
 for _,raw:=range plainFixtures(t){
  if _,ok:=decodePlainRecord(raw);!ok{t.Fatalf("plain path missed %s",raw)}
  a,err:=v.Decode(raw,"sensor");if err!=nil{t.Fatal(err)}
  b,err:=DecodeVerifiedResolved(raw,"sensor");if err!=nil||!reflect.DeepEqual(a,b){t.Fatal(a,b,err)}
  for i:=range raw{if _,ok:=decodePlainRecord(raw[:i]);ok{t.Fatalf("accepted truncated prefix %d",i)}}
  bad:=bytes.Replace(raw,[]byte("\"captured_length\":0"),[]byte("\"captured_length\":00"),1)
  if _,err=v.Decode(bad,"sensor");err==nil{t.Fatal("noncanonical integer accepted")}
 }
}
func FuzzPlainCandidateParity(f *testing.F){
 for _,raw:=range plainFixtures(f){f.Add(raw)}
 f.Fuzz(func(t *testing.T,raw []byte){
  var v Validator
  a,err:=v.Decode(raw,"")
  b,ref:=DecodeVerifiedResolved(raw,"")
  if (err==nil)!=(ref==nil)||err==nil&&!reflect.DeepEqual(a,b){t.Fatal("candidate decoder diverged",err,ref)}
 })
}
func BenchmarkCandidateValidation(b *testing.B){
 for i,raw:=range plainFixtures(b){
  name:=[]string{"ordinary","tagged","lldp"}[i]
  b.Run(name+"/direct",func(b *testing.B){var v Validator;b.ReportAllocs();b.SetBytes(int64(len(raw)));for j:=0;j<b.N;j++{if _,err:=v.Decode(raw,"sensor");err!=nil{b.Fatal(err)}}})
  b.Run(name+"/reference",func(b *testing.B){var v Validator;b.ReportAllocs();b.SetBytes(int64(len(raw)));for j:=0;j<b.N;j++{if _,err:=v.decodeReference(raw,"sensor");err!=nil{b.Fatal(err)}}})
 }
}
