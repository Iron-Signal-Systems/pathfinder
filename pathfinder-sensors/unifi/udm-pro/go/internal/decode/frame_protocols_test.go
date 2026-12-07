package decode

import (
 "encoding/binary"
 "testing"
 protocol "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationprotocol"
)

func TestSharedLayoutCandidate(t *testing.T){
 // IPv6 Hop-by-Hop -> UDP DHCPv6. Generic and protocol metadata
 // must use the same final transport header.
 b:=make([]byte,14+40+8+8+4);binary.BigEndian.PutUint16(b[12:14],0x86dd)
 b[14]=0x60;b[20]=0;binary.BigEndian.PutUint16(b[18:20],20)
 b[54]=17;binary.BigEndian.PutUint16(b[62:64],546);binary.BigEndian.PutUint16(b[64:66],547);binary.BigEndian.PutUint16(b[66:68],12);copy(b[70:],[]byte{1,0,0,7})
 r,x,ok:=FrameWithProtocols(b)
 if !ok||r.UDP==nil||r.UDP.Source!=546||r.Network.Protocol!="udp"||x.DHCPv6==nil||*x.DHCPv6.TransactionID!=7||x.State!=protocol.Complete{t.Fatal(r,x)}
 for i:=0;i<len(b);i++{FrameWithProtocols(b[:i])}
 // Ethernet padding beyond IPv4 length must not become DNS evidence.
 b=make([]byte,14+20+8+12);binary.BigEndian.PutUint16(b[12:14],0x0800);b[14]=0x45;b[23]=17;binary.BigEndian.PutUint16(b[16:18],28)
 binary.BigEndian.PutUint16(b[36:38],53);binary.BigEndian.PutUint16(b[38:40],8)
 r,x,ok=FrameWithProtocols(b);if !ok||r.DNS!=nil||x.State!=protocol.Complete{t.Fatal(r,x)}
}
func BenchmarkSharedLayoutCandidate(b *testing.B){
 p:=make([]byte,54);binary.BigEndian.PutUint16(p[12:14],0x0800);p[14]=0x45;p[23]=6;binary.BigEndian.PutUint16(p[16:18],40);p[46]=0x50
 b.Run("single_pass",func(b *testing.B){b.ReportAllocs();for i:=0;i<b.N;i++{FrameWithProtocols(p)}})
 b.Run("legacy_plus_dispatch",func(b *testing.B){b.ReportAllocs();for i:=0;i<b.N;i++{FrameV6(p);protocol.DecodeFrameProtocols(p)}})
}
