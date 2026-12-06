package capture

import (
 "testing"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
)
func TestSelfExclusionScope(t *testing.T) {
 rule:=SelfExclusion{Interface:"eth0",LocalMAC:"00:E0:4C:36:1E:94",LocalIP:"192.0.2.7",LocalPort:22}
 rules,err:=CompileSelfExclusions([]SelfExclusion{rule},[]string{"eth0"})
 if err!=nil {t.Fatal(err)}
 e:=observation.Ethernet{SourceMAC:"00:e0:4c:36:1e:94",DestinationMAC:"00:11:22:33:44:55"}
 n:=observation.Network{SourceIP:"192.0.2.7",DestinationIP:"192.0.2.8",Protocol:"tcp"}
 if !excludedTCP(rules,"eth0",e,&n,22,50000) {t.Fatal("local SSH response retained")}
 e.SourceMAC,e.DestinationMAC=e.DestinationMAC,e.SourceMAC
 n.SourceIP,n.DestinationIP=n.DestinationIP,n.SourceIP
 if !excludedTCP(rules,"eth0",e,&n,50000,22) {t.Fatal("local SSH request retained")}
 if excludedTCP(rules,"wlan0",e,&n,50000,22)||excludedTCP(rules,"eth0",e,&n,50000,443) {t.Fatal("unrelated traffic excluded")}
 n.Fragmented=true
 if excludedTCP(rules,"eth0",e,&n,50000,22) {t.Fatal("fragment excluded")}
 n.Fragmented=false;n.Protocol="udp"
 if excludedTCP(rules,"eth0",e,&n,50000,22) {t.Fatal("UDP excluded")}
 n.Protocol="tcp";e.DestinationMAC="00:11:22:33:44:66"
 if excludedTCP(rules,"eth0",e,&n,50000,22) {t.Fatal("foreign MAC excluded")}
}
func TestSelfExclusionRemoteScope(t *testing.T) {
 rule:=SelfExclusion{Interface:"eth0",LocalMAC:"00:11:22:33:44:55",LocalIP:"192.0.2.7",RemoteIP:"192.0.2.9",RemotePort:9443}
 rules,err:=CompileSelfExclusions([]SelfExclusion{rule},[]string{"eth0"})
 if err!=nil {t.Fatal(err)}
 e:=observation.Ethernet{SourceMAC:rule.LocalMAC}
 n:=observation.Network{SourceIP:rule.LocalIP,DestinationIP:rule.RemoteIP,Protocol:"tcp"}
 if !excludedTCP(rules,"eth0",e,&n,45000,9443) {t.Fatal("sender retained")}
 n.DestinationIP="192.0.2.10"
 if excludedTCP(rules,"eth0",e,&n,45000,9443) {t.Fatal("unrelated peer excluded")}
 rule.RemoteIP=""
 if _,err:=CompileSelfExclusions([]SelfExclusion{rule},[]string{"eth0"});err==nil {t.Fatal("unbounded remote service accepted")}
}
