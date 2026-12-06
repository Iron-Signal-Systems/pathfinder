package decode
import(
 "bytes"
 "encoding/binary"
 "encoding/json"
 "testing"
 "time"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/observationv6"
)
func compareNative(t *testing.T,frame []byte){
 t.Helper()
 old,ok:=Frame(frame);r,nativeOK:=FrameV6(frame)
 if ok!=nativeOK{t.Fatal("decode acceptance differs")}
 if !ok{return}
 at:=time.Unix(1796390400,123).UTC()
 o:=observation.New();o.Observed=old;o.ObservedAt=at;o.SensorID="Gateway"
 r.Context=o.Context;r.SensorID=o.SensorID;r.TimestampSource=o.TimestampSource;r.Interface=old.Interface;r.InterfaceIndex=old.InterfaceIndex
 want,err:=v6.Encode(o);if err!=nil{t.Fatal(err)}
 got,err:=v6.AppendNative(nil,&r,at);if err!=nil{t.Fatal(err)}
 if !bytes.Equal(got,want){t.Fatalf("native evidence differs\nwant %s\ngot %s",want,got)}
}
func nativeFixtures()[][]byte{
 tcp:=ipv4TCPFrameForTest("192.0.2.1","192.0.2.2",50000,443,tlsClientHelloForTest("test.example",true))
 dns:=make([]byte,12);binary.BigEndian.PutUint16(dns[4:6],1)
 dns=append(dns,encodeDNSNameForTest("example.com")...);dns=appendUint16ForTest(dns,1);dns=appendUint16ForTest(dns,1)
 udp:=make([]byte,14+20+8+len(dns));copy(udp,tcp[:34]);udp[23]=17
 binary.BigEndian.PutUint16(udp[36:38],53);binary.BigEndian.PutUint16(udp[38:40],uint16(8+len(dns)));copy(udp[42:],dns)
 arp:=make([]byte,42);binary.BigEndian.PutUint16(arp[12:14],etherTypeARP);binary.BigEndian.PutUint16(arp[14:16],1);binary.BigEndian.PutUint16(arp[16:18],etherTypeIPv4);arp[18]=6;arp[19]=4;binary.BigEndian.PutUint16(arp[20:22],1)
 ipv6:=make([]byte,14+40+8);binary.BigEndian.PutUint16(ipv6[12:14],etherTypeIPv6);ipv6[14]=0x60;ipv6[20]=58;ipv6[54]=128
 vlan:=append(append([]byte{},tcp[:12]...),0x81,0,0,10);vlan=append(vlan,tcp[12:]...)
 stp:=make([]byte,53);binary.BigEndian.PutUint16(stp[12:14],39);copy(stp[14:],[]byte{0x42,0x42,3})
 fragment:=append([]byte(nil),tcp...);fragment[21]=1
 return [][]byte{tcp,udp,arp,ipv6,vlan,stp,fragment,tcp[:34],tcp[:14],nil}
}
func TestNativeFrameEquivalence(t *testing.T){for _,f:=range nativeFixtures(){for i:=0;i<=len(f);i++{compareNative(t,f[:i])}}}
func FuzzNativeFrameEquivalence(f *testing.F){for _,b:=range nativeFixtures(){f.Add(b)};f.Fuzz(func(t *testing.T,b []byte){if len(b)>65536{return};compareNative(t,b)})}
func BenchmarkNativeFrame(b *testing.B){f:=nativeFixtures()[0];b.Run("legacy",func(b *testing.B){b.ReportAllocs();for i:=0;i<b.N;i++{Frame(f)}});b.Run("native",func(b *testing.B){b.ReportAllocs();for i:=0;i<b.N;i++{FrameV6(f)}})}

func TestTLSRecordSplitEquivalence(t *testing.T){
 payload:=tlsClientHelloForTest("test.example",true)
 handshake:=payload[5:]
 for split:=1;split<len(handshake);split++{
  wrap:=func(b []byte)[]byte{return append([]byte{22,3,1,byte(len(b)>>8),byte(len(b))},b...)}
  fragmented:=append(wrap(handshake[:split]),wrap(handshake[split:])...)
  packet:=ipv4TCPFrameForTest("192.0.2.1","192.0.2.2",50000,443,fragmented)
  before:=append([]byte(nil),packet...)
  compareNative(t,packet)
  r,ok:=FrameV6(packet)
  if !ok||r.TLS==nil||r.TLS.SNI!="test.example"{t.Fatalf("split %d lost SNI",split)}
  if !bytes.Equal(packet,before){t.Fatal("packet buffer mutated")}
 }
}
func BenchmarkFrameToJSON(b *testing.B){
 f:=nativeFixtures()[0];at:=time.Unix(1796390400,123).UTC()
 b.Run("legacy_v5_convert_marshal",func(b *testing.B){
  b.ReportAllocs()
  for i:=0;i<b.N;i++{
   x,ok:=Frame(f);if !ok{b.Fatal("decode")}
   o:=observation.New();o.Observed=x;o.ObservedAt=at;o.SensorID="Gateway"
   r,err:=v6.FromV5(o);if err!=nil{b.Fatal(err)}
   if _,err=json.Marshal(r);err!=nil{b.Fatal(err)}
  }
 })
 b.Run("native_append",func(b *testing.B){
  b.ReportAllocs();buf:=make([]byte,0,2048)
  for i:=0;i<b.N;i++{
   r,ok:=FrameV6(f);if !ok{b.Fatal("decode")}
   r.Context=observation.Context{Direction:observation.ValueNotKnown,NetworkName:observation.ValueNotKnown,SVI:observation.ValueNotKnown,Zone:observation.ValueNotKnown}
   r.SensorID="Gateway";r.TimestampSource=observation.ValueNotKnown;r.Interface=observation.ValueNotKnown
   var err error
   buf,err=v6.AppendNative(buf[:0],&r,at);if err!=nil{b.Fatal(err)}
  }
 })
}

func TestTrunkProtocolRecognition(t *testing.T) {
 for _,tc:=range []struct{name string;oui [3]byte;pid uint16;want string}{
  {"pvst",[3]byte{0,0,12},0x010b,"pvst"},
  {"cdp",[3]byte{0,0,12},0x2000,"cdp"},
  {"unknown SNAP",[3]byte{0,0,13},0x010b,"snap_oui_0x00000d_pid_0x010b"},
 }{
  t.Run(tc.name,func(t *testing.T){
   f:=make([]byte,14+8);binary.BigEndian.PutUint16(f[12:14],8)
   copy(f[14:],[]byte{0xaa,0xaa,3});copy(f[17:20],tc.oui[:]);binary.BigEndian.PutUint16(f[20:22],tc.pid)
   compareNative(t,f)
   r,ok:=FrameV6(f);if !ok||r.Ethernet.LLCProtocol!=tc.want{t.Fatalf("%+v",r.Ethernet)}
   compareNative(t,f[:21])
  })
 }
 for _,tc:=range []struct{typ uint16;want string}{{0x88cc,"lldp"},{0x888e,"eapol"},{0x8809,"slow_protocols"},{0x9999,"0x9999"}}{
  f:=make([]byte,14);binary.BigEndian.PutUint16(f[12:14],tc.typ)
  compareNative(t,f);r,ok:=FrameV6(f);if !ok||r.Ethernet.EtherType!=tc.want{t.Fatal(r.Ethernet)}
 }
 for _,tc:=range []struct{num byte;want string}{{88,"eigrp"},{89,"ospf"},{99,"ip_protocol_99"}}{
  f:=make([]byte,34);binary.BigEndian.PutUint16(f[12:14],etherTypeIPv4);f[14]=0x45;f[23]=tc.num;binary.BigEndian.PutUint16(f[16:18],20)
  compareNative(t,f);r,ok:=FrameV6(f);if !ok||r.Network==nil||r.Network.Protocol!=tc.want||r.Kind!="other_ip"{t.Fatal(r)}
 }
}
func TestMulticastDNSMetadata(t *testing.T){
 dns:=make([]byte,12);binary.BigEndian.PutUint16(dns[4:6],1)
 dns=append(dns,encodeDNSNameForTest("printer.local")...);dns=appendUint16ForTest(dns,1);dns=appendUint16ForTest(dns,1)
 f:=make([]byte,42+len(dns));binary.BigEndian.PutUint16(f[12:14],etherTypeIPv4);f[14]=0x45;f[23]=17
 binary.BigEndian.PutUint16(f[16:18],uint16(len(f)-14));copy(f[30:34],[]byte{224,0,0,251})
 binary.BigEndian.PutUint16(f[34:36],5353);binary.BigEndian.PutUint16(f[36:38],5353);binary.BigEndian.PutUint16(f[38:40],uint16(8+len(dns)));copy(f[42:],dns)
 compareNative(t,f)
 r,ok:=FrameV6(f);if !ok||r.UDP==nil||r.UDP.Destination!=5353||r.DNS==nil||r.DNS.QueryName!="printer.local"{t.Fatalf("%+v",r)}
 for i:=0;i<len(f);i++{compareNative(t,f[:i])}
}
