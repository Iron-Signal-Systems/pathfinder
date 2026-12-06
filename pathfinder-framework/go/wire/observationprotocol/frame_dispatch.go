package observationprotocol

import "encoding/binary"

// FrameProtocols is a candidate extension view, not an admitted wire
// record. State describes the framing/dispatch boundary; each protocol
// block has its own decode state. A nil block is not evidence of absence.
type FrameProtocols struct {
 State DecodeState `json:"state"`
 VLANs []VLANTag `json:"vlans,omitempty"`
 // Scalar header fields stay inline: pointer-to-local values would escape
 // to the heap on every ordinary packet. Presence is independent of zero.
 EtherTypeOrLength uint16 `json:"ethertype_or_length"`
 HasEtherTypeOrLength bool `json:"has_ethertype_or_length"`
 IPProtocol uint8 `json:"ip_protocol"`
 HasIPProtocol bool `json:"has_ip_protocol"`
 Fragment *IPFragment `json:"fragment,omitempty"`
 SpanningTree *SpanningTree `json:"spanning_tree,omitempty"`
 CDP *CDP `json:"cdp,omitempty"`
 LLDP *LLDP `json:"lldp,omitempty"`
 DHCPv4 *DHCPv4 `json:"dhcpv4,omitempty"`
 DHCPv6 *DHCPv6 `json:"dhcpv6,omitempty"`
 ND *NeighborDiscovery `json:"nd,omitempty"`
 EAPOL *EAPOL `json:"eapol,omitempty"`
 RADIUS *RADIUS `json:"radius,omitempty"`
 LocalName *LocalName `json:"local_name,omitempty"`
 EIGRP *EIGRP `json:"eigrp,omitempty"`
 OSPF *OSPF `json:"ospf,omitempty"`
 IGMP *IGMP `json:"igmp,omitempty"`
 SlowProtocol *SlowProtocol `json:"slow_protocol,omitempty"`
}
type VLANTag struct {
 TPID uint16 `json:"tpid"`
 TCI uint16 `json:"tci"`
}
type IPFragment struct {
 OffsetUnits uint16 `json:"offset_units"`
 More bool `json:"more"`
 Identification uint32 `json:"identification"`
}
const maxVLANStack=8
const maxIPv6Extensions=16

// DecodeFrameProtocols inspects one complete captured Ethernet frame, after
// Linux offload metadata restoration. It never retains a packet slice.
// No socket access, allocations based on untrusted counts, reassembly or
// active discovery. Generic observation evidence is the caller's separate
// responsibility and must be kept regardless of this result.
func DecodeFrameProtocols(frame []byte) FrameProtocols {
 r:=FrameProtocols{State:Truncated}
 if len(frame)<14{return r}
 typ:=binary.BigEndian.Uint16(frame[12:14]);p:=frame[14:]
 for typ==0x8100||typ==0x88a8||typ==0x9100{
  if len(r.VLANs)>=maxVLANStack{r.State=Unsupported;return r}
  if len(p)<4{return r}
  r.VLANs=append(r.VLANs,VLANTag{TPID:typ,TCI:binary.BigEndian.Uint16(p[:2])})
  typ=binary.BigEndian.Uint16(p[2:4]);p=p[4:]
 }
 r.EtherTypeOrLength=typ;r.HasEtherTypeOrLength=true;r.State=Complete
 if typ<=1500{
  if len(p)<int(typ){r.State=Truncated;return r}
  p=p[:int(typ)]
  if x,ok:=DecodeSpanningTree(p);ok{r.SpanningTree=&x;return r}
  if x,ok:=DecodeCDP(p);ok{r.CDP=&x;return r}
  return r
 }
 switch typ{
 case 0x0800:dispatchIPv4(&r,p)
 case 0x86dd:dispatchIPv6(&r,p)
 case 0x88cc:x:=DecodeLLDP(p);r.LLDP=&x
 case 0x888e:x:=DecodeEAPOL(p);r.EAPOL=&x
 case 0x8809:x:=DecodeSlowProtocol(p);r.SlowProtocol=&x
 }
 return r
}
func dispatchIPv4(r *FrameProtocols,p []byte){
 if len(p)<20{r.State=Truncated;return}
 n:=int(p[0]&15)*4;total:=int(binary.BigEndian.Uint16(p[2:4]))
 if p[0]>>4!=4||n<20||total<n{r.State=Malformed;return}
 if len(p)<total{r.State=Truncated;return}
 proto:=p[9];r.IPProtocol=proto;r.HasIPProtocol=true
 f:=binary.BigEndian.Uint16(p[6:8])
 if f&0x3fff!=0{
  r.Fragment=&IPFragment{OffsetUnits:f&0x1fff,More:f&0x2000!=0,Identification:uint32(binary.BigEndian.Uint16(p[4:6]))}
  r.State=Unsupported;return
 }
 dispatchIP(r,proto,p[n:total],false)
}
func dispatchIPv6(r *FrameProtocols,p []byte){
 if len(p)<40{r.State=Truncated;return}
 if p[0]>>4!=6{r.State=Malformed;return}
 n:=int(binary.BigEndian.Uint16(p[4:6]));next:=p[6]
 if n==0{
  // Empty payload is valid for No Next Header. Jumbo options require a
  // distinct contract; never read trailing padding as payload.
  r.IPProtocol=next;r.HasIPProtocol=true;if next!=59{r.State=Unsupported};return
 }
 if len(p)<40+n{r.State=Truncated;return};p=p[40:40+n]
 for i:=0;;i++{
  switch next{
  case 0,43,60,51,44:
   if i>=maxIPv6Extensions{r.State=Unsupported;return}
  default:
   r.IPProtocol=next;r.HasIPProtocol=true;dispatchIP(r,next,p,true);return
  }
  if len(p)<2{r.State=Truncated;return}
  size:=0
  switch next{
  case 0,43,60:size=(int(p[1])+1)*8
  case 51:size=(int(p[1])+2)*4;if size<12{r.State=Malformed;return}
  case 44:
   if len(p)<8{r.State=Truncated;return}
   f:=binary.BigEndian.Uint16(p[2:4])
   if r.Fragment!=nil{r.State=Malformed;return}
   r.Fragment=&IPFragment{OffsetUnits:f>>3,More:f&1!=0,Identification:binary.BigEndian.Uint32(p[4:8])}
   size=8
   if r.Fragment.OffsetUnits!=0||r.Fragment.More{
    r.State=Unsupported;return
   }
  }
  if len(p)<size{r.State=Truncated;return}
  next=p[0];p=p[size:]
 }
}
func dispatchIP(r *FrameProtocols,proto uint8,p []byte,ipv6 bool){
 switch proto{
 case 2:
  if !ipv6{x:=DecodeIGMP(p);r.IGMP=&x}
 case 17:dispatchUDP(r,p,ipv6)
 case 6:dispatchTCP(r,p)
 case 58:
  if ipv6{if x,ok:=DecodeNeighborDiscovery(p);ok{r.ND=&x}}
 case 88:x:=DecodeEIGRP(p);r.EIGRP=&x
 case 89:x:=DecodeOSPF(p);r.OSPF=&x
 case 50:r.State=Unsupported // encrypted ESP; no plaintext assumptions
 }
}
func dispatchUDP(r *FrameProtocols,p []byte,ipv6 bool){
 if len(p)<8{r.State=Truncated;return}
 src,dst,n:=binary.BigEndian.Uint16(p[:2]),binary.BigEndian.Uint16(p[2:4]),int(binary.BigEndian.Uint16(p[4:6]))
 if n<8{r.State=Malformed;return}
 if n>len(p){r.State=Truncated;return}
 p=p[8:n]
 port:=func(x uint16)bool{return src==x||dst==x}
 switch{
 case !ipv6&&(port(67)||port(68)):x:=DecodeDHCPv4(p);r.DHCPv4=&x
 case ipv6&&(port(546)||port(547)):x:=DecodeDHCPv6(p);r.DHCPv6=&x
 case port(1812)||port(1813)||port(1645)||port(1646)||port(3799):x:=DecodeRADIUS(p);r.RADIUS=&x
 case port(5355):x:=DecodeLLMNR(p);r.LocalName=&x
 case !ipv6&&port(137):x:=DecodeNBNS(p);r.LocalName=&x
 }
}
func dispatchTCP(r *FrameProtocols,p []byte){
 if len(p)<20{r.State=Truncated;return}
 n:=int(p[12]>>4)*4
 if n<20{r.State=Malformed;return}
 if len(p)<n{r.State=Truncated;return}
 src,dst:=binary.BigEndian.Uint16(p[:2]),binary.BigEndian.Uint16(p[2:4])
 if src!=5355&&dst!=5355{return}
 p=p[n:];if len(p)==0{return}
 // No TCP stream reconstruction. A single complete length-framed LLMNR
 // message is supported; segments/coalesced messages remain explicit.
 if len(p)<2{r.State=Truncated;return}
 length:=int(binary.BigEndian.Uint16(p[:2]))
 if length<12{r.State=Malformed;return}
 if len(p)-2<length{r.State=Truncated;return}
 x:=DecodeLLMNR(p[2:2+length]);r.LocalName=&x
 if len(p)!=2+length{r.State=Unsupported}
}
