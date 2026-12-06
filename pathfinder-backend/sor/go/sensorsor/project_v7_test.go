package sensorsor

import(
 "testing"
 "time"
 protocol "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationprotocol"
)
func TestCandidateControlProjection(t *testing.T){
 e:=NewRelationalNative()
 p:=controlProjector{e:e,at:time.Unix(1796500000,0).UTC(),id:"00000000-0000-0000-0000-000000000001"}
 zero:=uint16(0);s:="a\x00b"
 p.project(&protocol.ControlEvidence{VLANs:[]protocol.VLANTag{{TPID:0x8100,TCI:0}},LLDP:&protocol.LLDP{State:protocol.Complete,TLVs:[]protocol.LLDPTLV{{Type:3,Length:2,State:protocol.Complete,TTLSeconds:&zero},{Type:5,Length:3,State:protocol.Complete,Text:&s}}}})
 if p.err!=nil{t.Fatal(p.err)}
 for table,n:=range map[string]int{"sensor_observation_control":1,"sensor_observation_vlan_tag":1,"sensor_observation_lldp":1,"sensor_observation_lldp_tlvs":2}{
  if e.Tables[table].RowCount()!=n{t.Fatal(table)}
 }
 row:=e.Tables["sensor_observation_lldp_tlvs"]
 for i,n:=range row.Names{
  if n=="ttl_seconds"&&(row.NativeRows[0][i]!=int(0)||row.NativeRows[1][i]!=nil){t.Fatal("zero presence")}
  if n=="text"&&string(row.NativeRows[1][i].([]byte))!=s{t.Fatal("text bytes")}
 }
 if len(e.Tables)!=4{t.Fatal("unexpected table")}
}
func TestCandidateDHCPv6TreeProjection(t *testing.T){
 e:=NewRelationalNative();p:=controlProjector{e:e,at:time.Unix(1796500000,0),id:"00000000-0000-0000-0000-000000000001"}
 inner:=&protocol.DHCPv6{
  State:protocol.Complete,
  Options:[]protocol.DHCPv6Option{
   {Code:3,State:protocol.Complete,Children:[]protocol.DHCPv6Option{
    {Code:5,State:protocol.Complete,Addresses:[]string{"2001:db8::1"}},
   }},
  },
 }
 outer:=&protocol.DHCPv6{
  State:protocol.Complete,
  Options:[]protocol.DHCPv6Option{
   {Code:9,State:protocol.Complete,RelayMessage:inner},
  },
 }
 p.project(&protocol.ControlEvidence{DHCPv6:outer})
 if p.err!=nil{t.Fatal(p.err)}
 m,o:=e.Tables["sensor_observation_dhcp_v6"],e.Tables["sensor_observation_dhcp_v6_option"]
 if m.RowCount()!=2||o.RowCount()!=3{t.Fatal(m,o)}
 if m.NativeRows[1][2]!=1||m.NativeRows[1][3]!=0||m.NativeRows[1][4]!=0||o.NativeRows[2][2]!=1||o.NativeRows[2][4]!=0{t.Fatal("tree ordinals")}
}
