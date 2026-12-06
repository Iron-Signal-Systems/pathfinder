package observationprotocol

import (
 "bytes"
 "encoding/binary"
 "encoding/hex"
 "net/netip"
 "unicode/utf8"
)

// DHCPv4 preserves BOOTP header fields and ordered DHCP option occurrences.
// It does not establish authoritative lease state.
type DHCPv4 struct {
 State DecodeState `json:"state"`
 Header *DHCPv4Header `json:"header,omitempty"`
 Options []DHCPv4Option `json:"options"`
}
type DHCPv4Header struct {
 Operation uint8 `json:"operation"`
 HardwareType uint8 `json:"hardware_type"`
 HardwareLength uint8 `json:"hardware_length"`
 Hops uint8 `json:"hops"`
 TransactionID uint32 `json:"transaction_id"`
 Seconds uint16 `json:"seconds"`
 Flags uint16 `json:"flags"`
 ClientIP string `json:"client_ip"`
 YourIP string `json:"your_ip"`
 ServerIP string `json:"server_ip"`
 RelayIP string `json:"relay_ip"`
 HardwareAddressHex string `json:"hardware_address_hex"`
}
type DHCPv4Option struct {
 Area string `json:"area"`
 Code uint8 `json:"code"`
 Length uint8 `json:"length"`
 State DecodeState `json:"state"`
 Number *uint32 `json:"number,omitempty"`
 Addresses []string `json:"addresses,omitempty"`
 Text *string `json:"text,omitempty"`
 TextHex *string `json:"text_hex,omitempty"`
 IdentifierHex *string `json:"identifier_hex,omitempty"`
 RequestedOptions []uint8 `json:"requested_options,omitempty"`
}
func ipString(b []byte) string { a,_:=netip.AddrFromSlice(b);return a.String() }

// DecodeDHCPv4 expects a UDP payload selected by the caller using DHCP
// transport context. BOOTP without the DHCP cookie remains unsupported.
func DecodeDHCPv4(p []byte) DHCPv4 {
 r:=DHCPv4{State:Truncated,Options:[]DHCPv4Option{}}
 if len(p)<236{return r}
 h:=&DHCPv4Header{Operation:p[0],HardwareType:p[1],HardwareLength:p[2],Hops:p[3],TransactionID:binary.BigEndian.Uint32(p[4:8]),Seconds:binary.BigEndian.Uint16(p[8:10]),Flags:binary.BigEndian.Uint16(p[10:12]),ClientIP:ipString(p[12:16]),YourIP:ipString(p[16:20]),ServerIP:ipString(p[20:24]),RelayIP:ipString(p[24:28])}
 r.Header=h
 if h.HardwareLength>16||h.Operation<1||h.Operation>2 {r.State=Malformed;return r}
 h.HardwareAddressHex=hex.EncodeToString(p[28:28+int(h.HardwareLength)])
 if len(p)<240{return r}
 if !bytes.Equal(p[236:240],[]byte{99,130,83,99}){r.State=Unsupported;return r}
 r.State=Complete
 overload,ended:=decodeDHCPv4Area(&r,"options",p[240:])
 if !ended{return r}
 if overload&1!=0{decodeDHCPv4Area(&r,"file",p[108:236])}
 if overload&2!=0{decodeDHCPv4Area(&r,"sname",p[44:108])}
 return r
}
func mergeState(a,b DecodeState) DecodeState {
 if a==Malformed||b==Malformed{return Malformed}
 if a==Truncated||b==Truncated{return Truncated}
 if a==Unsupported||b==Unsupported{return Unsupported}
 return Complete
}
func decodeDHCPv4Area(r *DHCPv4,area string,p []byte)(uint8,bool){
 var overload uint8
 seenOverload:=false
 for len(p)>0{
  code:=p[0];p=p[1:]
  if code==0{continue};if code==255{return overload,true}
  o:=DHCPv4Option{Area:area,Code:code,State:Complete}
  if len(p)==0{o.State=Truncated;r.Options=append(r.Options,o);r.State=mergeState(r.State,o.State);return overload,false}
  o.Length=p[0];p=p[1:];n:=int(o.Length)
  if n>len(p){o.State=Truncated;r.Options=append(r.Options,o);r.State=mergeState(r.State,o.State);return overload,false}
  v:=p[:n];p=p[n:]
  switch code{
  case 1,28,50,54:
   if n!=4{o.State=Malformed}else{o.Addresses=[]string{ipString(v)}}
  case 3,6,42,44,45:
   if n==0||n%4!=0{o.State=Malformed}else{for i:=0;i<n;i+=4{o.Addresses=append(o.Addresses,ipString(v[i:i+4]))}}
  case 51,58,59:
   if n!=4{o.State=Malformed}else{x:=binary.BigEndian.Uint32(v);o.Number=&x}
  case 52,53:
   if n!=1{o.State=Malformed}else{x:=uint32(v[0]);o.Number=&x
    if code==52{if area!="options"||seenOverload||x<1||x>3{o.State=Malformed}else{overload=v[0];seenOverload=true}}
   }
  case 12,15,60:
   if utf8.Valid(v){s:=string(v);o.Text=&s}else{s:=hex.EncodeToString(v);o.TextHex=&s}
  case 55:
   o.RequestedOptions=append([]uint8{},v...)
  case 61:
   if n<2{o.State=Malformed}else{s:=hex.EncodeToString(v);o.IdentifierHex=&s}
  default:
   // Unknown values and credential/authentication options are not copied.
   o.State=Unsupported
  }
  r.Options=append(r.Options,o);r.State=mergeState(r.State,o.State)
 }
 r.State=mergeState(r.State,Truncated);return overload,false
}
