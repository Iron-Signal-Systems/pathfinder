package observationv6

import (
 "bytes"
 "encoding/json"
 "testing"
 "time"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
)
func checkCanonical(t *testing.T,r Record){
 t.Helper()
 want,err:=json.Marshal(r)
 got,e:=AppendCanonical([]byte("prefix"),r)
 if (err!=nil)!=(e!=nil){t.Fatalf("error mismatch %v %v",err,e)}
 if err!=nil{if string(got)!="prefix"{t.Fatal("prefix changed")};return}
 if !bytes.Equal(got,append([]byte("prefix"),want...)){t.Fatalf("canonical mismatch\nwant %s\ngot %s",want,got)}
}
func TestAppendCanonicalAllFields(t *testing.T){
 o:=fixture()
 for _,proto:=range []string{"tcp","udp","icmp","icmpv6","protocol_47",""}{
  o.Observed.Network.Protocol=proto
  o.Observed.Transport=v5.Transport{SourcePort:65535,DestinationPort:53,ICMPType:8,ICMPCode:1,TCPFlags:[]string{"ACK","SYN"}}
  o.Observed.ARP.Operation="request"
  o.Observed.DNS.Answers=[]v5.DNSRecord{{Class:"IN",Name:"x",TTL:4294967295,Type:"A",Value:"192.0.2.1"}}
  o.Observed.DNS.Questions=nil
  o.Observed.DNS.ResponseNames=[]string{}
  o.Observed.TLS=v5.TLS{ClientHelloObserved:true,SNI:"<&>\u2028\u2029\n\t\r\b\f\"\\\x00\xffé"}
  o.Enrichment.SourceNames=[]v5.NameRecord{{ObservedAt:time.Unix(123,456).UTC(),Source:"dns",Value:"x"}}
  for _,arp:=range []string{"request",v5.ValueNoRecord}{
   o.Observed.ARP.Operation=arp
   r,err:=FromV5(o);if err!=nil{t.Fatal(err)};checkCanonical(t,r)
  }
 }
 r,err:=FromV5(fixture());if err!=nil{t.Fatal(err)};checkCanonical(t,r)
 r.Enrichment=&v5.Enrichment{SourceNames:[]v5.NameRecord{{ObservedAt:time.Date(10000,1,1,0,0,0,0,time.UTC)}}};checkCanonical(t,r)
}
func FuzzAppendCanonicalString(f *testing.F){
 for _,s:=range []string{"","ascii","<&>\u2028\u2029","\"\\\n\x00\xff","日本語"}{f.Add(s)}
 f.Fuzz(func(t *testing.T,s string){r:=Record{SensorID:s,Kind:s,Context:v5.Context{Zone:s},DNS:&v5.DNS{ResponseNames:[]string{s}},TLS:&v5.TLS{SNI:s}};checkCanonical(t,r)})
}
func BenchmarkAppendCanonical(b *testing.B){
 o:=fixture();o.Observed.Network.Protocol="tcp";o.Observed.Transport.TCPFlags=[]string{"ACK"};r,err:=FromV5(o);if err!=nil{b.Fatal(err)}
 b.Run("standard",func(b *testing.B){b.ReportAllocs();for i:=0;i<b.N;i++{if _,err:=json.Marshal(r);err!=nil{b.Fatal(err)}}})
 b.Run("append_reused",func(b *testing.B){b.ReportAllocs();buf:=make([]byte,0,2048);for i:=0;i<b.N;i++{buf,err=AppendCanonical(buf[:0],r);if err!=nil{b.Fatal(err)}}})
}
