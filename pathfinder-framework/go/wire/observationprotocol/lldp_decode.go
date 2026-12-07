package observationprotocol

import (
 "encoding/binary"
 "encoding/hex"
 "net"
 "net/netip"
 "unicode/utf8"
)

// DecodeLLDP consumes the Ethernet payload after EtherType 0x88cc.
// End-of-LLDPDU terminates parsing; Ethernet padding is not a TLV.
func DecodeLLDP(p []byte) LLDP {
 r:=LLDP{State:Complete,TLVs:[]LLDPTLV{}}
 mandatory:=uint8(1)
 for len(p)>0 {
  if len(p)<2 {if r.State!=Malformed{r.State=Truncated};return r}
  h:=binary.BigEndian.Uint16(p[:2]);p=p[2:]
  t:=LLDPTLV{Type:uint8(h>>9),Length:h&0x1ff,State:Complete}
  n:=int(t.Length)
  if len(p)<n {t.State=Truncated;r.TLVs=append(r.TLVs,t);if r.State!=Malformed{r.State=Truncated};return r}
  v:=p[:n];p=p[n:]
  if mandatory<=3 {
   if t.Type!=mandatory{r.State=Malformed}else{mandatory++}
  }else if t.Type>=1&&t.Type<=3{r.State=Malformed}
  decodeLLDPTLV(&t,v)
  r.TLVs=append(r.TLVs,t)
  if t.State==Malformed{r.State=Malformed}else if t.State==Unsupported&&r.State==Complete{r.State=Unsupported}
  if t.Type==0 {
   if mandatory!=4{r.State=Malformed}
   return r
  }
 }
 if r.State!=Malformed{r.State=Truncated}
 return r
}

func decodeLLDPTLV(t *LLDPTLV,v []byte){
 switch t.Type {
 case 0:
  if len(v)!=0{t.State=Malformed}
 case 1,2:
  if len(v)<2||len(v)>256{t.State=Malformed;return}
  id:=&LLDPIdentifier{Subtype:v[0],ValueHex:hex.EncodeToString(v[1:])};t.Identifier=id
  if id.Subtype<1||id.Subtype>7{t.State=Unsupported;return}
  macType,netType:=uint8(4),uint8(5)
  if t.Type==2{macType,netType=3,4}
  switch id.Subtype {
  case macType:
   if len(v)!=7{t.State=Malformed;return};s:=net.HardwareAddr(v[1:]).String();id.MAC=&s
  case netType:
   if len(v)<3{t.State=Malformed;return}
   id.IP,t.State=lldpIP(v[1],v[2:])
  default:
   if utf8.Valid(v[1:]){s:=string(v[1:]);id.Text=&s}
  }
 case 3:
  if len(v)!=2{t.State=Malformed;return};n:=binary.BigEndian.Uint16(v);t.TTLSeconds=&n
 case 4,5,6:
  lldpText(t,v)
 case 7:
  if len(v)!=4{t.State=Malformed;return}
  t.Capabilities=&LLDPCapabilities{Supported:binary.BigEndian.Uint16(v[:2]),Enabled:binary.BigEndian.Uint16(v[2:])}
 case 8:
  decodeLLDPManagement(t,v)
 case 127:
  decodeLLDPOrganization(t,v)
 default:
  t.State=Unsupported
 }
}
func lldpText(t *LLDPTLV,v []byte){
 if utf8.Valid(v){s:=string(v);t.Text=&s}else{s:=hex.EncodeToString(v);t.TextHex=&s}
}
func lldpIP(family uint8,v []byte)(*string,DecodeState){
 if family!=1&&family!=2{return nil,Unsupported}
 if family==1&&len(v)!=4||family==2&&len(v)!=16{return nil,Malformed}
 ip,_:=netip.AddrFromSlice(v);s:=ip.String();return &s,Complete
}
func decodeLLDPManagement(t *LLDPTLV,v []byte){
 if len(v)<1{t.State=Malformed;return}
 n:=int(v[0])
 if n<2||n>32||len(v)<1+n+6{t.State=Malformed;return}
 tail:=v[1+n:]
 oidLen:=int(tail[5])
 if len(tail)!=6+oidLen{t.State=Malformed;return}
 m:=&LLDPManagement{AddressFamily:v[1],AddressHex:hex.EncodeToString(v[2:1+n]),InterfaceSubtype:tail[0],InterfaceNumber:binary.BigEndian.Uint32(tail[1:5]),OIDHex:hex.EncodeToString(tail[6:])}
 m.IP,t.State=lldpIP(m.AddressFamily,v[2:1+n]);t.Management=m
}
func decodeLLDPOrganization(t *LLDPTLV,v []byte){
 if len(v)<4{t.State=Malformed;return}
 o:=&LLDPOrganization{OUI:uint32(v[0])<<16|uint32(v[1])<<8|uint32(v[2]),Subtype:v[3]};t.Organization=o;v=v[4:]
 switch {
 case o.OUI==0x0080c2&&o.Subtype==1:
  if len(v)!=2{t.State=Malformed;return};n:=binary.BigEndian.Uint16(v);o.PortVLAN=&n
 case o.OUI==0x0012bb&&o.Subtype==1:
  if len(v)!=3{t.State=Malformed;return};n:=binary.BigEndian.Uint16(v[:2]);c:=v[2];o.MEDCapabilities=&n;o.MEDDeviceClass=&c
 case o.OUI==0x0012bb&&o.Subtype==2:
  if len(v)!=4{t.State=Malformed;return}
  bits:=uint32(v[1])<<16|uint32(v[2])<<8|uint32(v[3])
  o.MEDPolicy=&LLDPMEDPolicy{Application:v[0],Unknown:bits&(1<<23)!=0,Tagged:bits&(1<<22)!=0,Reserved:bits&(1<<21)!=0,VLAN:uint16((bits>>9)&0xfff),Priority:uint8((bits>>6)&7),DSCP:uint8(bits&63)}
 case o.OUI==0x0012bb&&o.Subtype>=5&&o.Subtype<=11:
  // Hardware, firmware, software, serial, manufacturer, model, asset ID.
  lldpText(t,v)
 default:
  t.State=Unsupported
 }
}
