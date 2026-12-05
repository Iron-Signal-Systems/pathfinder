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
