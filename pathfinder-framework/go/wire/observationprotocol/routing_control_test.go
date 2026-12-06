package observationprotocol
import("encoding/binary";"testing")
func TestRoutingMetadata(t *testing.T){
 e:=make([]byte,20);e[0]=2;e[1]=5;binary.BigEndian.PutUint16(e[18:],100)
 e=append(e,0,1,0,12,1,0,1,0,0,0,0,15)
 r:=DecodeEIGRP(e);if r.State!=Complete||r.Header.AutonomousSystem!=100||*r.TLVs[0].HoldSeconds!=15{t.Fatal(r)}
 if DecodeEIGRP(e[:len(e)-1]).State!=Truncated{t.Fatal("EIGRP truncation")}
 for _,v:=range []byte{2,3}{
  size:=24;if v==3{size=16}
  o:=make([]byte,size+24);o[0]=v;o[1]=1;binary.BigEndian.PutUint16(o[2:4],uint16(len(o)));copy(o[4:8],[]byte{192,0,2,1});copy(o[size+20:],[]byte{192,0,2,2})
  r:=DecodeOSPF(o);if r.State!=Complete||r.Header.RouterID!="192.0.2.1"||r.Hello.Neighbors[0]!="192.0.2.2"{t.Fatal(r)}
  if DecodeOSPF(o[:len(o)-1]).State!=Truncated{t.Fatal("OSPF truncation")}
 }
}
func TestIGMPv3Records(t *testing.T){
 p:=[]byte{0x22,0,0,0,0,0,0,1,1,0,0,1,239,1,2,3,192,0,2,9}
 r:=DecodeIGMP(p);if r.State!=Complete||len(r.Groups)!=1||r.Groups[0].Address!="239.1.2.3"||r.Groups[0].Sources[0]!="192.0.2.9"{t.Fatal(r)}
 if DecodeIGMP(p[:len(p)-1]).State!=Truncated{t.Fatal("IGMP truncation")}
}
func TestLACPParticipants(t *testing.T){
 p:=[]byte{1,1};a:=make([]byte,20);a[0]=1;a[1]=20;copy(a[4:10],[]byte{0,1,2,3,4,5});a[15]=7;a[16]=0x3f
 p=append(p,a...);a[0]=2;p=append(p,a...);c:=make([]byte,16);c[0]=3;c[1]=16;p=append(p,c...);p=append(p,0,0)
 r:=DecodeSlowProtocol(p);if r.State!=Complete||len(r.TLVs)!=4||r.TLVs[0].Participant.SystemMAC!="00:01:02:03:04:05"||r.TLVs[0].Participant.Port!=7{t.Fatal(r)}
 if DecodeSlowProtocol(p[:len(p)-1]).State!=Truncated{t.Fatal("LACP truncation")}
}
func FuzzRoutingControl(f *testing.F){f.Add([]byte{1,1});f.Add([]byte{});f.Fuzz(func(t *testing.T,p []byte){DecodeEIGRP(p);DecodeOSPF(p);DecodeIGMP(p);DecodeSlowProtocol(p)})}
