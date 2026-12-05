package observationv6
import (
 "bytes"
 "encoding/json"
 "reflect"
 "testing"
 "time"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/observation"
)
func fixture()v5.Observation{
 o:=v5.New();o.SensorID="Gateway";o.ObservedAt=time.Unix(1796390400,123456789).UTC()
 o.TimestampSource=v5.TimestampSourceKernelSoftwareNS;o.Observed.Interface="eth0"
 o.Observed.InterfaceIndex=2;o.Observed.CapturedLength=64
 o.Observed.Ethernet.SourceMAC="aa:bb:cc:dd:ee:ff";o.Observed.Ethernet.DestinationMAC="00:11:22:33:44:55"
 o.Observed.Network.Family="ipv4";o.Observed.Network.SourceIP="192.0.2.1";o.Observed.Network.DestinationIP="192.0.2.2"
 return o
}
func TestProtocolSpecificRoundTrip(t *testing.T){
 for _,name:=range []string{"tcp","udp","icmp","arp","other_ip","other_l2","dns","tls","residual","empty"}{
  t.Run(name,func(t *testing.T){
   o:=fixture()
   switch name{
   case "tcp","tls","residual":o.Observed.Network.Protocol="tcp";o.Observed.Transport.SourcePort=1234;o.Observed.Transport.DestinationPort=443;o.Observed.Transport.TCPFlags=[]string{"ACK"}
   case "udp","dns":o.Observed.Network.Protocol="udp";o.Observed.Transport.DestinationPort=53
   case "icmp":o.Observed.Network.Protocol="icmp";o.Observed.Transport.ICMPType=8
   case "arp":o.Observed.Network=v5.New().Observed.Network;o.Observed.ARP.Operation="request";o.Observed.ARP.SenderIP="192.0.2.1"
   case "other_ip":o.Observed.Network.Protocol="protocol_47"
   case "other_l2":o.Observed.Network=v5.New().Observed.Network
   case "empty":o.Context.Zone="";o.Context.NetworkName=v5.ValueNoRecord;o.Observed.Network.Protocol="udp";o.Observed.Transport.TCPFlags=nil
   }
   if name=="dns"{o.Observed.DNS.MessageType="query";o.Observed.DNS.QueryName="";o.Observed.DNS.QueryType="A";o.Observed.DNS.Questions=[]v5.DNSQuestion{{Name:"",Type:"A"}}}
   if name=="tls"{o.Observed.TLS.ClientHelloObserved=true;o.Observed.TLS.SNI=v5.ValueNoRecord}
   if name=="residual"{o.Observed.Transport.ICMPType=7;o.Enrichment.SourceNames=[]v5.NameRecord{{ObservedAt:o.ObservedAt,Source:"test",Value:"host"}}}
   wire,err:=Encode(o);if err!=nil{t.Fatal(err)}
   var r Record
   if err=json.Unmarshal(wire,&r);err!=nil{t.Fatal(err)}
   got,err:=ToV5(r);if err!=nil{t.Fatal(err)}
   if !reflect.DeepEqual(o,got){t.Fatalf("semantic mismatch: %#v != %#v",o,got)}
   if name=="tcp"{
    old,_:=json.Marshal(o)
    for _,block:=range [][]byte{[]byte("\"dns\":"),[]byte("\"arp\":"),[]byte("\"tls\":"),[]byte("\"icmp\":"),[]byte("\"udp\":"),[]byte("\"enrichment\":")}{if bytes.Contains(wire,block){t.Fatalf("unrelated block %s",block)}}
    if len(wire)>=len(old){t.Fatalf("V6=%d V5=%d",len(wire),len(old))}
    t.Logf("representative TCP V5=%d V6=%d",len(old),len(wire))
   }
  })
 }
}
func TestInvalidTextAndKind(t *testing.T){
 o:=fixture();o.Observed.Network.Protocol="tcp"
 r,err:=FromV5(o);if err!=nil{t.Fatal(err)}
 r.Kind="udp"
 if _,err=ToV5(r);err==nil{t.Fatal("wrong kind accepted")}
 r,err=FromV5(o);if err!=nil{t.Fatal(err)}
 r.UnknownText|=1<<63
 if _,err=ToV5(r);err==nil{t.Fatal("unknown mask accepted")}
 r,err=FromV5(o);if err!=nil{t.Fatal(err)}
 r.NoRecordText|=1
 if _,err=ToV5(r);err==nil{t.Fatal("nonempty sentinel accepted")}
}
