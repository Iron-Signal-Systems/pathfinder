package observationprotocol

import (
 "encoding/binary"
 "testing"
)
func extEther(typ uint16,p []byte)[]byte{
 b:=make([]byte,14);binary.BigEndian.PutUint16(b[12:14],typ);return append(b,p...)
}
func extIPv4(proto uint8,p []byte)[]byte{
 b:=make([]byte,20);b[0]=0x45;b[9]=proto;binary.BigEndian.PutUint16(b[2:4],uint16(20+len(p)));return append(b,p...)
}
func extIPv6(proto uint8,p []byte)[]byte{
 b:=make([]byte,40);b[0]=0x60;b[6]=proto;binary.BigEndian.PutUint16(b[4:6],uint16(len(p)));return append(b,p...)
}
func extUDP(src,dst uint16,p []byte)[]byte{
 b:=make([]byte,8);binary.BigEndian.PutUint16(b[:2],src);binary.BigEndian.PutUint16(b[2:4],dst);binary.BigEndian.PutUint16(b[4:6],uint16(8+len(p)));return append(b,p...)
}
func TestFrameDispatchVLANAndLLC(t *testing.T){
 p:=ieee(bpduFixture(true))
 b:=extEther(0x88a8,append([]byte{0xa0,20,0x81,0,0,10,0,byte(len(p))},p...))
 b=append(b,0xff,0xff)
 r:=DecodeFrameProtocols(b)
 if r.State!=Complete||len(r.VLANs)!=2||r.VLANs[0].TCI!=0xa014||r.VLANs[1].TCI!=10||r.SpanningTree==nil||r.SpanningTree.State!=Complete{t.Fatal(r)}
 c:=cdpFrame(cdpTLV(1,[]byte("switch")))
 x:=DecodeFrameProtocols(extEther(uint16(len(c)),c));if x.CDP==nil||x.CDP.State!=Complete{t.Fatal(x)}
 for i:=0;i<len(b);i++{DecodeFrameProtocols(b[:i])}
}
func TestFrameDispatchIPAndTransportBounds(t *testing.T){
 d:=dhcp4Fixture()
 p:=extIPv4(17,extUDP(67,68,d))
 b:=extEther(0x0800,p);b=append(b,0xff,0xff)
 r:=DecodeFrameProtocols(b)
 if r.State!=Complete||r.DHCPv4==nil||r.DHCPv4.State!=Complete{t.Fatal(r)}
 p[6]=0x20
 r=DecodeFrameProtocols(extEther(0x0800,p));if r.Fragment==nil||r.DHCPv4!=nil||r.State!=Unsupported{t.Fatal(r)}
 p[6]=0;binary.BigEndian.PutUint16(p[24:26],65535)
 r=DecodeFrameProtocols(extEther(0x0800,p));if r.State!=Truncated||r.DHCPv4!=nil{t.Fatal(r)}
 nd:=make([]byte,16);nd[0]=134
 chain:=append([]byte{60,0,0,0,0,0,0,0,58,0,0,0,0,0,0,0},nd...)
 r=DecodeFrameProtocols(extEther(0x86dd,extIPv6(0,chain)))
 if r.State!=Complete||r.ND==nil||r.ND.Router==nil||!r.HasIPProtocol||r.IPProtocol!=58{t.Fatal(r)}
 frag:=append([]byte{58,0,0,1,0,0,0,1},nd...)
 r=DecodeFrameProtocols(extEther(0x86dd,extIPv6(44,frag)));if r.State!=Unsupported||r.ND!=nil||r.Fragment==nil{t.Fatal(r)}
 frag[3]=0
 r=DecodeFrameProtocols(extEther(0x86dd,extIPv6(44,frag)));if r.State!=Complete||r.ND==nil{t.Fatal(r)}
}
func TestFrameDispatchAllFamilies(t *testing.T){
 tests:=[]struct{name string;f []byte;present func(FrameProtocols)bool}{
 {"lldp",extEther(0x88cc,append(lldpMandatory(),0,0)),func(r FrameProtocols)bool{return r.LLDP!=nil}},
 {"eapol",extEther(0x888e,[]byte{2,1,0,0}),func(r FrameProtocols)bool{return r.EAPOL!=nil}},
 {"lacp",extEther(0x8809,[]byte{1,1}),func(r FrameProtocols)bool{return r.SlowProtocol!=nil}},
 {"dhcp6",extEther(0x86dd,extIPv6(17,extUDP(546,547,[]byte{1,0,0,1}))),func(r FrameProtocols)bool{return r.DHCPv6!=nil}},
 {"radius",extEther(0x0800,extIPv4(17,extUDP(1812,50000,make([]byte,20)))),func(r FrameProtocols)bool{return r.RADIUS!=nil}},
 {"llmnr",extEther(0x0800,extIPv4(17,extUDP(5355,50000,make([]byte,12)))),func(r FrameProtocols)bool{return r.LocalName!=nil&&r.LocalName.Protocol=="llmnr"}},
 {"nbns",extEther(0x0800,extIPv4(17,extUDP(137,137,make([]byte,12)))),func(r FrameProtocols)bool{return r.LocalName!=nil&&r.LocalName.Protocol=="nbns"}},
 {"eigrp",extEther(0x0800,extIPv4(88,make([]byte,20))),func(r FrameProtocols)bool{return r.EIGRP!=nil}},
 {"ospf",extEther(0x86dd,extIPv6(89,make([]byte,16))),func(r FrameProtocols)bool{return r.OSPF!=nil}},
 {"igmp",extEther(0x0800,extIPv4(2,make([]byte,8))),func(r FrameProtocols)bool{return r.IGMP!=nil}},
 }
 for _,tc:=range tests{t.Run(tc.name,func(t *testing.T){r:=DecodeFrameProtocols(tc.f);if r.State!=Complete||!tc.present(r){t.Fatal(r)}})}
}
func FuzzFrameProtocols(f *testing.F){f.Add([]byte{});f.Add(extEther(0x0800,extIPv4(17,extUDP(67,68,dhcp4Fixture()))));f.Fuzz(func(t *testing.T,p []byte){DecodeFrameProtocols(p)})}

var dispatchResult FrameProtocols

func TestOrdinaryDispatchNoHeapAllocation(t *testing.T){
 // The returned value deliberately escapes to a package global, as it can
 // in a queue. Ordinary traffic must not allocate optional protocol blocks
 // or heap-backed scalar header fields.
 tcp:=make([]byte,20);tcp[12]=0x50;binary.BigEndian.PutUint16(tcp[2:4],443)
 for _,tc:=range []struct{name string;f []byte}{
  {"ipv4_tcp",extEther(0x0800,extIPv4(6,tcp))},
  {"ipv4_udp",extEther(0x0800,extIPv4(17,extUDP(50000,12345,[]byte{1,2,3})))},
  {"ipv6_udp",extEther(0x86dd,extIPv6(17,extUDP(50000,12345,[]byte{1,2,3})))},
  {"other_l2",extEther(0x9999,nil)},
 }{
  t.Run(tc.name,func(t *testing.T){
   if allocs:=testing.AllocsPerRun(1000,func(){dispatchResult=DecodeFrameProtocols(tc.f)});allocs!=0{t.Fatalf("ordinary path allocated %.2f objects/frame",allocs)}
   if dispatchResult.State!=Complete||!dispatchResult.HasEtherTypeOrLength{t.Fatal(dispatchResult)}
  })
 }
}
func TestHeaderPresenceAndZero(t *testing.T){
 r:=DecodeFrameProtocols(nil);if r.HasEtherTypeOrLength||r.HasIPProtocol{t.Fatal(r)}
 r=DecodeFrameProtocols(extEther(0,nil));if !r.HasEtherTypeOrLength||r.EtherTypeOrLength!=0||r.HasIPProtocol{t.Fatal(r)}
 r=DecodeFrameProtocols(extEther(0x0800,extIPv4(0,nil)));if !r.HasIPProtocol||r.IPProtocol!=0{t.Fatal(r)}
}
func BenchmarkFrameProtocolDispatch(b *testing.B){
 tcp:=make([]byte,20);tcp[12]=0x50;binary.BigEndian.PutUint16(tcp[2:4],443)
 for _,tc:=range []struct{name string;f []byte}{
  {"ordinary_tcp",extEther(0x0800,extIPv4(6,tcp))},
  {"ordinary_udp",extEther(0x0800,extIPv4(17,extUDP(50000,12345,nil)))},
  {"tagged_tcp",extEther(0x8100,append([]byte{0,20,8,0},extIPv4(6,tcp)...))},
  {"dhcp",extEther(0x0800,extIPv4(17,extUDP(67,68,dhcp4Fixture())))},
  {"lldp",extEther(0x88cc,append(lldpMandatory(),0,0))},
 }{b.Run(tc.name,func(b *testing.B){b.ReportAllocs();b.SetBytes(int64(len(tc.f)));b.ResetTimer();for i:=0;i<b.N;i++{dispatchResult=DecodeFrameProtocols(tc.f)}})}
}
