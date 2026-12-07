package observationprotocol
import (
 "encoding/binary"
 "testing"
)
func lldpTLV(typ uint8,v []byte)[]byte{
 b:=make([]byte,2);binary.BigEndian.PutUint16(b,uint16(typ)<<9|uint16(len(v)));return append(b,v...)
}
func lldpMandatory()[]byte{
 b:=lldpTLV(1,[]byte{4,0,1,2,3,4,5})
 b=append(b,lldpTLV(2,[]byte{5,'G','i','1'})...)
 return append(b,lldpTLV(3,[]byte{0,120})...)
}
func TestLLDPDiscovery(t *testing.T){
 b:=lldpMandatory()
 bits:=uint32(1<<22|20<<9|5<<6|46)
 for _,v:=range [][]byte{
 lldpTLV(5,[]byte("switch-a")),
 lldpTLV(7,[]byte{0,0x14,0,4}),
 lldpTLV(8,[]byte{5,1,192,0,2,1,2,0,0,0,7,0}),
 lldpTLV(127,[]byte{0,0x80,0xc2,1,0,10}),
 lldpTLV(127,[]byte{0,0x12,0xbb,1,0,3,3}),
 lldpTLV(127,[]byte{0,0x12,0xbb,2,1,byte(bits>>16),byte(bits>>8),byte(bits)}),
 lldpTLV(127,[]byte{0,0x12,0xbb,10,'p','h','o','n','e'}),
 lldpTLV(0,nil),
 }{b=append(b,v...)}
 r:=DecodeLLDP(append(append([]byte{},b...),0xff,0xff))
 if r.State!=Complete||len(r.TLVs)!=11{t.Fatal(r)}
 if *r.TLVs[0].Identifier.MAC!="00:01:02:03:04:05"||*r.TLVs[1].Identifier.Text!="Gi1"||*r.TLVs[2].TTLSeconds!=120{t.Fatal(r)}
 if *r.TLVs[5].Management.IP!="192.0.2.1"||r.TLVs[5].Management.InterfaceNumber!=7||*r.TLVs[6].Organization.PortVLAN!=10{t.Fatal(r)}
 p:=r.TLVs[8].Organization.MEDPolicy
 if !p.Tagged||p.Unknown||p.VLAN!=20||p.Priority!=5||p.DSCP!=46{t.Fatal(p)}
 for i:=0;i<len(b);i++{if x:=DecodeLLDP(b[:i]);x.State==Complete{t.Fatalf("complete prefix %d",i)}}
}
func TestLLDPInvalidAndUnknown(t *testing.T){
 for _,tc:=range []struct{v []byte;want DecodeState}{
 {lldpTLV(0,nil),Malformed},
 {append(lldpMandatory(),0,1,0),Malformed},
 {append(lldpMandatory(),0xfe,5,0),Truncated},
 {append(append(lldpMandatory(),lldpTLV(8,[]byte{255})...),0,0),Malformed},
 {append(append(lldpMandatory(),lldpTLV(127,[]byte{1,2,3,4})...),0,0),Unsupported},
 {append(append(lldpMandatory(),lldpTLV(3,[]byte{0,1})...),0,0),Malformed},
 }{if r:=DecodeLLDP(tc.v);r.State!=tc.want{t.Fatalf("want %s got %+v",tc.want,r)}}
}
func FuzzLLDP(f *testing.F){f.Add(append(lldpMandatory(),0,0));f.Add([]byte{});f.Fuzz(func(t *testing.T,b []byte){DecodeLLDP(b)})}
