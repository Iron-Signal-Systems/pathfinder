package observationprotocol

import (
 "bytes"
 "encoding/binary"
 "encoding/hex"
 "net/netip"
 "unicode/utf8"
)

// DecodeCDP expects the IEEE 802.3 LLC payload bounded by the declared
// length. Unknown TLV headers are retained in order; arbitrary unknown
// values are not copied into evidence. The checksum is observed, not verified.
func DecodeCDP(llc []byte) (CDP,bool) {
 var r CDP
 if len(llc)<8 || !bytes.Equal(llc[:8],[]byte{0xaa,0xaa,3,0,0,0x0c,0x20,0}) {return r,false}
 r.State=Truncated
 r.TLVs=[]CDPTLV{}
 p:=llc[8:]
 if len(p)<4{return r,true}
 r.Header=&CDPHeader{Version:p[0],TTLSeconds:p[1],Checksum:binary.BigEndian.Uint16(p[2:4])}
 p=p[4:]
 if r.Header.Version!=1 && r.Header.Version!=2 {r.State=Unsupported;return r,true}
 r.State=Complete
 for len(p)>0 {
  if len(p)<4 {r.State=Truncated;return r,true}
  t:=CDPTLV{Type:binary.BigEndian.Uint16(p[:2]),Length:binary.BigEndian.Uint16(p[2:4])}
  n:=int(t.Length)
  if n<4 {t.State=Malformed;r.TLVs=append(r.TLVs,t);r.State=Malformed;return r,true}
  if n>len(p) {t.State=Truncated;r.TLVs=append(r.TLVs,t);r.State=Truncated;return r,true}
  decodeCDPTLV(&t,p[4:n])
  r.TLVs=append(r.TLVs,t)
  if t.State==Malformed {r.State=Malformed} else if t.State==Unsupported&&r.State==Complete {r.State=Unsupported}
  p=p[n:]
 }
 return r,true
}

func decodeCDPTLV(t *CDPTLV,p []byte){
 t.State=Complete
 switch t.Type {
 case 1,3,5,6,9,0x14,0x18: // device, port, version, platform, VTP, system, external port
  if utf8.Valid(p){s:=string(p);t.Text=&s}else{s:=hex.EncodeToString(p);t.TextHex=&s}
 case 4:
  if len(p)!=4{t.State=Malformed;return};v:=binary.BigEndian.Uint32(p);t.Capabilities=&v
 case 0x0a:
  if len(p)!=2{t.State=Malformed;return};v:=binary.BigEndian.Uint16(p);t.NativeVLAN=&v
 case 0x0b:
  if len(p)!=1{t.State=Malformed;return};v:=p[0];t.Duplex=&v
  if v>1{t.State=Unsupported}
 case 0x11:
  if len(p)!=4{t.State=Malformed;return};v:=binary.BigEndian.Uint32(p);t.MTU=&v
 case 2,0x16:
  decodeCDPAddresses(t,p)
 default:
  t.State=Unsupported
 }
}

func decodeCDPAddresses(t *CDPTLV,p []byte){
 if len(p)<4{t.State=Malformed;return}
 count:=binary.BigEndian.Uint32(p[:4]);t.AddressCount=&count;p=p[4:]
 // Each entry requires at least four framing bytes. Never allocate based
 // solely on the untrusted advertised count.
 if uint64(count)>uint64(len(p)/4){t.State=Malformed;return}
 for i:=uint32(0);i<count;i++{
  if len(p)<2{t.State=Malformed;return}
  typ,pl:=p[0],int(p[1]);p=p[2:]
  if len(p)<pl+2{t.State=Malformed;return}
  proto:=p[:pl];al:=binary.BigEndian.Uint16(p[pl:pl+2]);p=p[pl+2:]
  if len(p)<int(al){t.State=Malformed;return}
  addr:=p[:int(al)];p=p[int(al):]
  a:=CDPAddress{ProtocolType:typ,ProtocolHex:hex.EncodeToString(proto),AddressLength:al,State:Complete}
  switch {
  case typ==1&&bytes.Equal(proto,[]byte{0xcc}):
   if al!=4{a.State=Malformed}else{v,_:=netip.AddrFromSlice(addr);s:=v.String();a.IP=&s}
  case typ==2&&bytes.Equal(proto,[]byte{0xaa,0xaa,3,0,0,0,0x86,0xdd}):
   if al!=16{a.State=Malformed}else{v,_:=netip.AddrFromSlice(addr);s:=v.String();a.IP=&s}
  default:a.State=Unsupported
  }
  t.Addresses=append(t.Addresses,a)
  if a.State==Malformed{t.State=Malformed}else if a.State==Unsupported&&t.State==Complete{t.State=Unsupported}
 }
 if len(p)!=0{t.State=Malformed}
}
