package decode
import(
 "bytes"
 "encoding/binary"
 "testing"
 "time"
 "github.com/Iron-Signal-Systems/pathfinder/sensors/unifi/udm-pro/internal/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/sensors/unifi/udm-pro/internal/observationv6"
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
