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

// DecodeFrameProtocols is the standalone convenience entry point.
func DecodeFrameProtocols(frame []byte) FrameProtocols {
 return DecodeScannedProtocols(frame,ScanFrame(frame))
}

// DecodeScannedProtocols is for trusted synchronous callers using the
// layout returned by ScanFrame on the same immutable frame.
func DecodeScannedProtocols(frame []byte,l FrameLayout) FrameProtocols {
 r:=FrameProtocols{State:l.State,EtherTypeOrLength:l.EtherTypeOrLength,HasEtherTypeOrLength:l.HasEtherTypeOrLength,IPProtocol:l.IPProtocol,HasIPProtocol:l.HasIPProtocol}
 if l.VLANCount>0{r.VLANs=append([]VLANTag(nil),l.VLANs[:l.VLANCount]...)}
 if l.HasFragment{x:=l.Fragment;r.Fragment=&x}
 if l.State!=Complete||!l.HasEtherTypeOrLength{return r}
 typ:=l.EtherTypeOrLength
 p:=frame[l.NetworkOffset:l.NetworkEnd]
 if typ<=1500{
  if x,ok:=DecodeSpanningTree(p);ok{r.SpanningTree=&x;return r}
  if x,ok:=DecodeCDP(p);ok{r.CDP=&x};return r
 }
 switch typ{
 case 0x88cc:x:=DecodeLLDP(p);r.LLDP=&x
 case 0x888e:x:=DecodeEAPOL(p);r.EAPOL=&x
 case 0x8809:x:=DecodeSlowProtocol(p);r.SlowProtocol=&x
 }
 if !l.HasTransport{return r}
 p=frame[l.TransportOffset:l.TransportEnd]
 switch l.IPProtocol{
 case 2:if l.IPVersion==4{x:=DecodeIGMP(p);r.IGMP=&x}
 case 58:if l.IPVersion==6{if x,ok:=DecodeNeighborDiscovery(p);ok{r.ND=&x}}
 case 88:x:=DecodeEIGRP(p);r.EIGRP=&x
 case 89:x:=DecodeOSPF(p);r.OSPF=&x
 case 6,17:
  if !l.HasPayload{return r}
  p=frame[l.PayloadOffset:l.PayloadEnd]
  port:=func(x uint16)bool{return l.SourcePort==x||l.DestinationPort==x}
  if l.IPProtocol==6{
   if !port(5355)||len(p)==0{return r}
   if len(p)<2{r.State=Truncated;return r}
   n:=int(binary.BigEndian.Uint16(p[:2]))
   if n<12{r.State=Malformed;return r}
   if len(p)-2<n{r.State=Truncated;return r}
   x:=DecodeLLMNR(p[2:2+n]);r.LocalName=&x
   if len(p)!=2+n{r.State=Unsupported};return r
  }
  switch{
  case l.IPVersion==4&&(port(67)||port(68)):x:=DecodeDHCPv4(p);r.DHCPv4=&x
  case l.IPVersion==6&&(port(546)||port(547)):x:=DecodeDHCPv6(p);r.DHCPv6=&x
  case port(1812)||port(1813)||port(1645)||port(1646)||port(3799):x:=DecodeRADIUS(p);r.RADIUS=&x
  case port(5355):x:=DecodeLLMNR(p);r.LocalName=&x
  case l.IPVersion==4&&port(137):x:=DecodeNBNS(p);r.LocalName=&x
  }
 }
 return r
}
