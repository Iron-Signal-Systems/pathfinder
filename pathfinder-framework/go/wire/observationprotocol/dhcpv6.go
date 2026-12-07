package observationprotocol

import (
 "encoding/binary"
 "encoding/hex"
)

type DHCPv6 struct {
 State DecodeState `json:"state"`
 MessageType *uint8 `json:"message_type,omitempty"`
 TransactionID *uint32 `json:"transaction_id,omitempty"`
 Relay *DHCPv6Relay `json:"relay,omitempty"`
 Options []DHCPv6Option `json:"options"`
}
type DHCPv6Relay struct {
 HopCount uint8 `json:"hop_count"`
 LinkAddress string `json:"link_address"`
 PeerAddress string `json:"peer_address"`
}
type DHCPv6Option struct {
 Code uint16 `json:"code"`
 Length uint16 `json:"length"`
 State DecodeState `json:"state"`
 IdentifierHex *string `json:"identifier_hex,omitempty"`
 IAID *uint32 `json:"iaid,omitempty"`
 T1 *uint32 `json:"t1,omitempty"`
 T2 *uint32 `json:"t2,omitempty"`
 PreferredLifetime *uint32 `json:"preferred_lifetime,omitempty"`
 ValidLifetime *uint32 `json:"valid_lifetime,omitempty"`
 PrefixLength *uint8 `json:"prefix_length,omitempty"`
 Addresses []string `json:"addresses,omitempty"`
 StatusCode *uint16 `json:"status_code,omitempty"`
 RequestedOptions []uint16 `json:"requested_options,omitempty"`
 Children []DHCPv6Option `json:"children,omitempty"`
 RelayMessage *DHCPv6 `json:"relay_message,omitempty"`
}
const dhcpv6MaxDepth=16
func DecodeDHCPv6(p []byte) DHCPv6{return decodeDHCPv6(p,0)}
func decodeDHCPv6(p []byte,depth int) DHCPv6{
 r:=DHCPv6{State:Truncated,Options:[]DHCPv6Option{}}
 if depth>dhcpv6MaxDepth{r.State=Unsupported;return r}
 if len(p)<1{return r}
 t:=p[0];r.MessageType=&t
 if t==12||t==13{
  if len(p)<34{return r}
  r.Relay=&DHCPv6Relay{HopCount:p[1],LinkAddress:ipString(p[2:18]),PeerAddress:ipString(p[18:34])};p=p[34:]
 }else{
  if t<1||t>11{r.State=Unsupported;return r}
  if len(p)<4{return r}
  x:=uint32(p[1])<<16|uint32(p[2])<<8|uint32(p[3]);r.TransactionID=&x;p=p[4:]
 }
 r.Options,r.State=decodeDHCPv6Options(p,depth)
 return r
}
func decodeDHCPv6Options(p []byte,depth int)([]DHCPv6Option,DecodeState){
 out:=[]DHCPv6Option{};state:=Complete
 if depth>dhcpv6MaxDepth{return out,Unsupported}
 for len(p)>0{
  if len(p)<4{return out,mergeState(state,Truncated)}
  o:=DHCPv6Option{Code:binary.BigEndian.Uint16(p[:2]),Length:binary.BigEndian.Uint16(p[2:4]),State:Complete}
  p=p[4:];n:=int(o.Length)
  if n>len(p){o.State=Truncated;out=append(out,o);return out,mergeState(state,o.State)}
  v:=p[:n];p=p[n:]
  decodeDHCPv6Option(&o,v,depth)
  state=mergeState(state,o.State);out=append(out,o)
 }
 return out,state
}
func decodeDHCPv6Option(o *DHCPv6Option,v []byte,depth int){
 u32:=func(b []byte)*uint32{x:=binary.BigEndian.Uint32(b);return &x}
 children:=func(b []byte){o.Children,o.State=decodeDHCPv6Options(b,depth+1)}
 switch o.Code{
 case 1,2:
  if len(v)<3||len(v)>128{o.State=Malformed;return}
  s:=hex.EncodeToString(v);o.IdentifierHex=&s
 case 3,25:
  if len(v)<12{o.State=Malformed;return}
  o.IAID=u32(v[:4]);o.T1=u32(v[4:8]);o.T2=u32(v[8:12]);children(v[12:])
 case 4: // legacy IA_TA, preserved for historical/older equipment
  if len(v)<4{o.State=Malformed;return};o.IAID=u32(v[:4]);children(v[4:])
 case 5:
  if len(v)<24{o.State=Malformed;return}
  o.Addresses=[]string{ipString(v[:16])};o.PreferredLifetime=u32(v[16:20]);o.ValidLifetime=u32(v[20:24]);children(v[24:])
 case 26:
  if len(v)<25||v[8]>128{o.State=Malformed;return}
  o.PreferredLifetime=u32(v[:4]);o.ValidLifetime=u32(v[4:8]);n:=v[8];o.PrefixLength=&n;o.Addresses=[]string{ipString(v[9:25])};children(v[25:])
 case 6:
  if len(v)%2!=0{o.State=Malformed;return}
  o.RequestedOptions=[]uint16{};for i:=0;i<len(v);i+=2{o.RequestedOptions=append(o.RequestedOptions,binary.BigEndian.Uint16(v[i:i+2]))}
 case 9:
  if depth>=dhcpv6MaxDepth{o.State=Unsupported;return}
  r:=decodeDHCPv6(v,depth+1);o.RelayMessage=&r;o.State=r.State
 case 13:
  if len(v)<2{o.State=Malformed;return};x:=binary.BigEndian.Uint16(v[:2]);o.StatusCode=&x
 case 23:
  if len(v)==0||len(v)%16!=0{o.State=Malformed;return}
  for i:=0;i<len(v);i+=16{o.Addresses=append(o.Addresses,ipString(v[i:i+16]))}
 default:
  // No authentication/reconfigure key or arbitrary vendor payload retention.
  o.State=Unsupported
 }
}
