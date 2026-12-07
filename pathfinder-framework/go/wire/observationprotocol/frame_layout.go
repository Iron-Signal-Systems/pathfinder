package observationprotocol

import "encoding/binary"

// FrameLayout is transient scalar metadata. Offsets refer to the exact
// original frame, valid only during its owner's synchronous decode.
// It contains no packet slices, pointers or heap-backed collections.
type FrameLayout struct {
 State DecodeState
 VLANs [maxVLANStack]VLANTag
 VLANCount uint8
 EtherTypeOrLength uint16
 HasEtherTypeOrLength bool
 NetworkOffset, NetworkEnd int
 IPVersion uint8
 IPProtocol uint8
 HasIPProtocol bool
 IPHeaderPresent bool
 DSCP, ECN, HopLimit uint8
 IPLength uint32
 SourceOffset, DestinationOffset, AddressLength int
 Fragment IPFragment
 HasFragment bool
 TransportOffset, TransportEnd int
 HasTransport bool
 HasPorts bool
 SourcePort, DestinationPort uint16
 TCPFlags uint8
 HasICMP bool
 ICMPType, ICMPCode uint8
 PayloadOffset, PayloadEnd int
 HasPayload bool
}

// ScanFrame reads framing and transport boundaries once, without
// allocating. Application decoders receive only the resulting bounded
// payload. No IP reassembly or TCP stream reconstruction is attempted.
func ScanFrame(frame []byte) FrameLayout {
 l:=FrameLayout{State:Truncated}
 if len(frame)<14{return l}
 typ:=binary.BigEndian.Uint16(frame[12:14]);off:=14
 for typ==0x8100||typ==0x88a8||typ==0x9100{
  if int(l.VLANCount)>=len(l.VLANs){l.State=Unsupported;return l}
  if len(frame)-off<4{return l}
  l.VLANs[l.VLANCount]=VLANTag{TPID:typ,TCI:binary.BigEndian.Uint16(frame[off:off+2])};l.VLANCount++
  typ=binary.BigEndian.Uint16(frame[off+2:off+4]);off+=4
 }
 l.EtherTypeOrLength=typ;l.HasEtherTypeOrLength=true;l.NetworkOffset=off;l.NetworkEnd=len(frame);l.State=Complete
 if typ<=1500{
  if len(frame)-off<int(typ){l.State=Truncated;return l}
  l.NetworkEnd=off+int(typ);return l
 }
 switch typ{
 case 0x0800:scanIPv4(&l,frame)
 case 0x86dd:scanIPv6(&l,frame)
 }
 return l
}
func scanIPv4(l *FrameLayout,frame []byte){
 off:=l.NetworkOffset;p:=frame[off:]
 if len(p)<20{l.State=Truncated;return}
 n:=int(p[0]&15)*4;total:=int(binary.BigEndian.Uint16(p[2:4]))
 if p[0]>>4!=4||n<20||total<n{l.State=Malformed;return}
 if len(p)<n{l.State=Truncated;return}
 l.IPVersion=4;l.IPHeaderPresent=true;l.SourceOffset=off+12;l.DestinationOffset=off+16;l.AddressLength=4
 l.DSCP=p[1]>>2;l.ECN=p[1]&3;l.HopLimit=p[8];l.IPLength=uint32(total)
 l.IPProtocol=p[9];l.HasIPProtocol=true
 f:=binary.BigEndian.Uint16(p[6:8])
 if f&0x3fff!=0{l.HasFragment=true;l.Fragment=IPFragment{OffsetUnits:f&0x1fff,More:f&0x2000!=0,Identification:uint32(binary.BigEndian.Uint16(p[4:6]))}}
 if len(p)<total{l.State=Truncated;return}
 l.NetworkEnd=off+total
 if l.HasFragment{l.State=Unsupported;return}
 scanTransport(l,frame,off+n,l.NetworkEnd)
}
func scanIPv6(l *FrameLayout,frame []byte){
 off:=l.NetworkOffset;p:=frame[off:]
 if len(p)<40{l.State=Truncated;return}
 if p[0]>>4!=6{l.State=Malformed;return}
 n:=int(binary.BigEndian.Uint16(p[4:6]));next:=p[6]
 l.IPVersion=6;l.IPHeaderPresent=true;l.SourceOffset=off+8;l.DestinationOffset=off+24;l.AddressLength=16
 tc:=(p[0]&15)<<4|p[1]>>4;l.DSCP=tc>>2;l.ECN=tc&3;l.HopLimit=p[7];l.IPLength=uint32(40+n)
 l.IPProtocol=next;l.HasIPProtocol=true
 if n==0{l.NetworkEnd=off+40;if next!=59{l.State=Unsupported};return}
 if len(p)<40+n{l.State=Truncated;return}
 l.NetworkEnd=off+40+n;pos:=off+40
 for i:=0;;i++{
  switch next{case 0,43,60,51,44:if i>=maxIPv6Extensions{l.State=Unsupported;return}
  default:scanTransport(l,frame,pos,l.NetworkEnd);return}
  p=frame[pos:l.NetworkEnd]
  if len(p)<2{l.State=Truncated;return}
  size:=0
  switch next{
  case 0,43,60:size=(int(p[1])+1)*8
  case 51:size=(int(p[1])+2)*4;if size<12{l.State=Malformed;return}
  case 44:
   if len(p)<8{l.State=Truncated;return}
   if l.HasFragment{l.State=Malformed;return}
   f:=binary.BigEndian.Uint16(p[2:4]);l.HasFragment=true;l.Fragment=IPFragment{OffsetUnits:f>>3,More:f&1!=0,Identification:binary.BigEndian.Uint32(p[4:8])};size=8
   if l.Fragment.OffsetUnits!=0||l.Fragment.More{l.State=Unsupported;return}
  }
  if len(p)<size{l.State=Truncated;return}
  next=p[0];l.IPProtocol=next;pos+=size
 }
}
func scanTransport(l *FrameLayout,frame []byte,off,end int){
 l.TransportOffset=off;l.TransportEnd=end;l.HasTransport=true
 p:=frame[off:end]
 switch l.IPProtocol{
 case 6:
  if len(p)<20{l.State=Truncated;return}
  l.HasPorts=true;l.SourcePort=binary.BigEndian.Uint16(p[:2]);l.DestinationPort=binary.BigEndian.Uint16(p[2:4]);l.TCPFlags=p[13]
  n:=int(p[12]>>4)*4
  if n<20{l.State=Malformed;return}
  if len(p)<n{l.State=Truncated;return}
  l.PayloadOffset=off+n;l.PayloadEnd=end;l.HasPayload=true
 case 17:
  if len(p)<8{l.State=Truncated;return}
  l.HasPorts=true;l.SourcePort=binary.BigEndian.Uint16(p[:2]);l.DestinationPort=binary.BigEndian.Uint16(p[2:4])
  n:=int(binary.BigEndian.Uint16(p[4:6]))
  if n<8{l.State=Malformed;return}
  if n>len(p){l.State=Truncated;return}
  l.PayloadOffset=off+8;l.PayloadEnd=off+n;l.HasPayload=true
 case 1,58:
  if len(p)<2{l.State=Truncated;return}
  l.HasICMP=true;l.ICMPType=p[0];l.ICMPCode=p[1]
 case 50:l.State=Unsupported
 }
}
