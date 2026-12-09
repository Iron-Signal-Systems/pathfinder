package capture

import(
 "net/netip"
 "testing"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
)
func TestExactUploadTuple(t *testing.T){
 tuple:=UploadTuple{Interface:"wlan0",InterfaceIndex:2,LocalMAC:"02:00:00:00:00:01",Local:netip.MustParseAddrPort("192.0.2.10:48064"),Remote:netip.MustParseAddrPort("198.51.100.2:9443")}
 m,err:=CompileUploadTuples([]UploadTuple{tuple});if err!=nil{t.Fatal(err)}
 e:=observation.Ethernet{SourceMAC:tuple.LocalMAC,DestinationMAC:"02:00:00:00:00:02"}
 n:=observation.Network{Protocol:"tcp",SourceIP:"192.0.2.10",DestinationIP:"198.51.100.2"}
 if !m.Matches("wlan0",2,e,&n,48064,9443){t.Fatal("outbound missed")}
 if m.Matches("wlan0",2,e,&n,48065,9443)||m.Matches("wlan0",2,e,&n,48064,443)||m.Matches("eth0",2,e,&n,48064,9443)||m.Matches("wlan0",3,e,&n,48064,9443){t.Fatal("unrelated traffic excluded")}
 n.SourceIP,n.DestinationIP=n.DestinationIP,n.SourceIP
 e.SourceMAC,e.DestinationMAC=e.DestinationMAC,e.SourceMAC
 if !m.Matches("wlan0",2,e,&n,9443,48064){t.Fatal("inbound missed")}
 n.Fragmented=true
 if m.Matches("wlan0",2,e,&n,9443,48064){t.Fatal("fragment excluded")}
 n.Fragmented=false;n.Protocol="udp"
 if m.Matches("wlan0",2,e,&n,9443,48064){t.Fatal("UDP excluded")}
 n.Protocol="tcp";e.DestinationMAC="02:00:00:00:00:03"
 if m.Matches("wlan0",2,e,&n,9443,48064){t.Fatal("unrelated MAC excluded")}
}
func TestUploadTupleIPv6AndValidation(t *testing.T){
 tuple:=UploadTuple{Interface:"en0",InterfaceIndex:5,LocalMAC:"02:00:00:00:00:01",Local:netip.MustParseAddrPort("[2001:db8::1]:2345"),Remote:netip.MustParseAddrPort("[2001:db8::2]:9443")}
 m,e:=CompileUploadTuples([]UploadTuple{tuple});if e!=nil{t.Fatal(e)}
 if !m.Matches("en0",5,observation.Ethernet{SourceMAC:tuple.LocalMAC},&observation.Network{Protocol:"tcp",SourceIP:"2001:0db8::1",DestinationIP:"2001:db8::2"},2345,9443){t.Fatal("IPv6 missed")}
 if _,e=CompileUploadTuples([]UploadTuple{tuple,tuple});e==nil{t.Fatal("duplicate")}
 tuple.Local=netip.MustParseAddrPort("[2001:db8::1]:0")
 if _,e=CompileUploadTuples([]UploadTuple{tuple});e==nil{t.Fatal("wildcard port accepted")}
}
