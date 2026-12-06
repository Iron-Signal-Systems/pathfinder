package observationprotocol

import (
 "encoding/binary"
 "encoding/hex"
 "unicode/utf8"
)

type NeighborDiscovery struct {
 State DecodeState `json:"state"`
 Type uint8 `json:"type"`
 Code *uint8 `json:"code,omitempty"`
 Checksum *uint16 `json:"checksum,omitempty"`
 Reserved *uint32 `json:"reserved,omitempty"`
 Target *string `json:"target,omitempty"`
 Destination *string `json:"destination,omitempty"`
 Router *NDRouterAdvertisement `json:"router,omitempty"`
 AdvertisementFlags *uint32 `json:"advertisement_flags,omitempty"`
 Options []NDOption `json:"options"`
}
type NDRouterAdvertisement struct {
 CurrentHopLimit uint8 `json:"current_hop_limit"`
 Flags uint8 `json:"flags"`
 RouterLifetimeSeconds uint16 `json:"router_lifetime_seconds"`
 ReachableTimeMS uint32 `json:"reachable_time_ms"`
 RetransTimerMS uint32 `json:"retrans_timer_ms"`
}
type NDOption struct {
 Type uint8 `json:"type"`
 LengthUnits uint8 `json:"length_units"`
 State DecodeState `json:"state"`
 LinkAddressHex *string `json:"link_address_hex,omitempty"`
 Prefix *string `json:"prefix,omitempty"`
 PrefixLength *uint8 `json:"prefix_length,omitempty"`
 Flags *uint8 `json:"flags,omitempty"`
 ValidLifetime *uint32 `json:"valid_lifetime,omitempty"`
 PreferredLifetime *uint32 `json:"preferred_lifetime,omitempty"`
 Lifetime *uint32 `json:"lifetime,omitempty"`
 MTU *uint32 `json:"mtu,omitempty"`
 Addresses []string `json:"addresses,omitempty"`
 Names []string `json:"names,omitempty"`
}

// DecodeNeighborDiscovery expects a bounded ICMPv6 message, selected after
// IPv6 header traversal. It never asserts that a received advertisement is
// legitimate. Hop limit, source address and checksum validation belong to
// the enclosing packet context.
func DecodeNeighborDiscovery(p []byte)(NeighborDiscovery,bool){
 var r NeighborDiscovery
 if len(p)==0||p[0]<133||p[0]>137{return r,false}
 r=NeighborDiscovery{Type:p[0],State:Truncated,Options:[]NDOption{}}
 if len(p)<4{return r,true}
 code:=p[1];sum:=binary.BigEndian.Uint16(p[2:4]);r.Code=&code;r.Checksum=&sum
 size:=8
 switch r.Type{case 134:size=16;case 135,136:size=24;case 137:size=40}
 if len(p)<size{return r,true}
 r.State=Complete
 if code!=0{r.State=Malformed}
 switch r.Type{
 case 134:
  r.Router=&NDRouterAdvertisement{CurrentHopLimit:p[4],Flags:p[5],RouterLifetimeSeconds:binary.BigEndian.Uint16(p[6:8]),ReachableTimeMS:binary.BigEndian.Uint32(p[8:12]),RetransTimerMS:binary.BigEndian.Uint32(p[12:16])}
 case 136:
  x:=binary.BigEndian.Uint32(p[4:8]);r.AdvertisementFlags=&x
 default:
  x:=binary.BigEndian.Uint32(p[4:8]);r.Reserved=&x
 }
 if r.Type>=135{s:=ipString(p[8:24]);r.Target=&s}
 if r.Type==137{s:=ipString(p[24:40]);r.Destination=&s}
 p=p[size:]
 for len(p)>0{
  if len(p)<2{r.State=mergeState(r.State,Truncated);return r,true}
  o:=NDOption{Type:p[0],LengthUnits:p[1],State:Complete}
  n:=int(o.LengthUnits)*8
  if n==0{o.State=Malformed;r.Options=append(r.Options,o);r.State=Malformed;return r,true}
  if n>len(p){o.State=Truncated;r.Options=append(r.Options,o);r.State=mergeState(r.State,o.State);return r,true}
  decodeNDOption(&o,p[:n]);p=p[n:];r.Options=append(r.Options,o);r.State=mergeState(r.State,o.State)
 }
 return r,true
}
func decodeNDOption(o *NDOption,p []byte){
 u32:=func(v []byte)*uint32{x:=binary.BigEndian.Uint32(v);return &x}
 switch o.Type{
 case 1,2:
  // Keep the complete link-address option bytes; the link type determines
  // whether these represent an Ethernet MAC or another address format.
  s:=hex.EncodeToString(p[2:]);o.LinkAddressHex=&s
 case 3:
  if len(p)!=32||p[2]>128{o.State=Malformed;return}
  n,f:=p[2],p[3];s:=ipString(p[16:32]);o.PrefixLength=&n;o.Flags=&f;o.Prefix=&s
  o.ValidLifetime=u32(p[4:8]);o.PreferredLifetime=u32(p[8:12])
 case 5:
  if len(p)!=8{o.State=Malformed;return};o.MTU=u32(p[4:8])
 case 24:
  if p[2]>128||(len(p)!=8&&len(p)!=16&&len(p)!=24)||int(p[2])>(len(p)-8)*8{o.State=Malformed;return}
  n,f:=p[2],p[3];var addr [16]byte;copy(addr[:],p[8:]);s:=ipString(addr[:]);o.Prefix=&s;o.PrefixLength=&n;o.Flags=&f;o.Lifetime=u32(p[4:8])
 case 25:
  if len(p)<24||(len(p)-8)%16!=0{o.State=Malformed;return}
  o.Lifetime=u32(p[4:8]);for i:=8;i<len(p);i+=16{o.Addresses=append(o.Addresses,ipString(p[i:i+16]))}
 case 31:
  if len(p)<16{o.State=Malformed;return};o.Lifetime=u32(p[4:8]);o.Names,o.State=decodeNDNames(p[8:])
 default:o.State=Unsupported
 }
}
func decodeNDNames(p []byte)([]string,DecodeState){
 var names []string
 for len(p)>0{
  if p[0]==0{for _,b:=range p{if b!=0{return names,Malformed}};break}
  var name []byte
  for {
   if len(p)==0{return names,Malformed}
   n:=int(p[0]);p=p[1:]
   if n==0{break}
   if n>63||n>len(p)||len(name)+n+1>253||!utf8.Valid(p[:n]){return names,Malformed}
   // Retain only ordinary labels in this initial representation.
   for _,b:=range p[:n]{if b=='.'||b==0{return names,Unsupported}}
   if len(name)>0{name=append(name,'.')};name=append(name,p[:n]...);p=p[n:]
  }
  names=append(names,string(name))
 }
 if len(names)==0{return names,Malformed};return names,Complete
}
