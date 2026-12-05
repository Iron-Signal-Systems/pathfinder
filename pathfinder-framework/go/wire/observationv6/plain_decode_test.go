package observationv6

import(
 "reflect"
 "testing"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
)
func TestPlainWireDecoder(t *testing.T){
 for _,proto:=range []string{"tcp","udp","icmp","icmpv6","unknown"}{
  o:=fixture();o.Observed.Network.Protocol=proto
  o.Observed.DNS.Questions=[]v5.DNSQuestion{{Name:"example.net",Type:"A"}}
  o.Observed.DNS.Answers=[]v5.DNSRecord{{Name:"example.net",Type:"A",TTL:3600,Value:"192.0.2.1"}}
  o.Observed.Transport.TCPFlags=[]string{"syn","ack"}
  o.Enrichment=v5.New().Enrichment
  raw,e:=Encode(o);if e!=nil{t.Fatal(e)}
  got,ok:=decodePlainWire(raw);want,e:=decodeWire(raw,o.SensorID)
  if !ok||e!=nil||!reflect.DeepEqual(got,want){t.Fatalf("plain mismatch %s ok=%v err=%v",proto,ok,e)}
 }
}
func FuzzPlainWireDecoder(f *testing.F){
 o:=fixture();o.Enrichment=v5.New().Enrichment
 for _,proto:=range []string{"tcp","udp","icmp","unknown"}{
  o.Observed.Network.Protocol=proto;b,e:=Encode(o);if e!=nil{f.Fatal(e)};f.Add(b)
 }
 f.Add([]byte("{}"))
 f.Fuzz(func(t *testing.T,raw []byte){
  if len(raw)>MaxArchiveRecordBytes{return}
  fast,ok:=decodePlainWire(raw);if !ok{return}
  // decodeWire additionally checks identity and version; compare native
  // public behavior and decoded values, not just syntax.
  got,e:=decodeNativeWire(raw,"");want,old:=decodeWire(raw,"")
  if (e==nil)!=(old==nil)||(e==nil&&(!reflect.DeepEqual(got,want)||!reflect.DeepEqual(fast,want))){t.Fatalf("plain decoder drift: %v %v",e,old)}
 })
}
func BenchmarkPlainWireDecode(b *testing.B){
 o:=fixture();o.Enrichment=v5.New().Enrichment;o.Observed.Network.Protocol="tcp"
 raw,e:=Encode(o);if e!=nil{b.Fatal(e)}
 if _,ok:=decodePlainWire(raw);!ok{b.Fatal("fixture not fast path")}
 for _,tc:=range []struct{name string;fn func([]byte,string)(Record,error)}{{"historical",decodeWire},{"native",decodeNativeWire}}{
  b.Run(tc.name,func(b *testing.B){b.ReportAllocs();for i:=0;i<b.N;i++{if _,e:=tc.fn(raw,o.SensorID);e!=nil{b.Fatal(e)}}})
 }
}
