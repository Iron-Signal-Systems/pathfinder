package observationprotocol
import("encoding/binary";"encoding/hex";"unicode/utf8")

// RADIUS stores only an explicit allowlist of non-secret attributes.
// Authenticators, passwords, EAP method data and unknown attribute values
// are never retained. The message does not establish verified AAA identity.
type RADIUS struct{
 State DecodeState `json:"state"`
 Header *RADIUSHeader `json:"header,omitempty"`
 Attributes []RADIUSAttribute `json:"attributes"`
}
type RADIUSHeader struct{
 Code uint8 `json:"code"`
 Identifier uint8 `json:"identifier"`
 Length uint16 `json:"length"`
}
type RADIUSAttribute struct{
 Type uint8 `json:"type"`
 Length uint8 `json:"length"`
 State DecodeState `json:"state"`
 Text *string `json:"text,omitempty"`
 TextHex *string `json:"text_hex,omitempty"`
 Number *uint32 `json:"number,omitempty"`
 Address *string `json:"address,omitempty"`
 VendorID *uint32 `json:"vendor_id,omitempty"`
}
func DecodeRADIUS(p []byte) RADIUS{
 r:=RADIUS{State:Truncated,Attributes:[]RADIUSAttribute{}}
 if len(p)<4{return r}
 h:=&RADIUSHeader{Code:p[0],Identifier:p[1],Length:binary.BigEndian.Uint16(p[2:4])};r.Header=h
 if h.Length<20||h.Length>4096{r.State=Malformed;return r}
 if len(p)<int(h.Length){return r}
 p=p[20:int(h.Length)];r.State=Complete
 switch h.Code{case 1,2,3,4,5,11,12,13,40,41,42,43,44,45:default:r.State=Unsupported}
 for len(p)>0{
  if len(p)<2{r.State=mergeState(r.State,Truncated);return r}
  a:=RADIUSAttribute{Type:p[0],Length:p[1],State:Complete}
  n:=int(a.Length)
  if n<2{a.State=Malformed;r.Attributes=append(r.Attributes,a);r.State=Malformed;return r}
  if n>len(p){a.State=Truncated;r.Attributes=append(r.Attributes,a);r.State=mergeState(r.State,a.State);return r}
  v:=p[2:n];p=p[n:]
  switch a.Type{
  case 4,8,9,14:
   if len(v)!=4{a.State=Malformed}else{s:=ipString(v);a.Address=&s}
  case 95,168:
   if len(v)!=16{a.State=Malformed}else{s:=ipString(v);a.Address=&s}
  case 5,6,7,10,27,28,29,40,41,42,43,45,46,47,48,49,51,52,53,55,61,62,64,65:
   if len(v)!=4{a.State=Malformed}else{x:=binary.BigEndian.Uint32(v);a.Number=&x}
  case 30,31,32,44,87:
   if utf8.Valid(v){s:=string(v);a.Text=&s}else{s:=hex.EncodeToString(v);a.TextHex=&s}
  case 26:
   if len(v)<4{a.State=Malformed}else{x:=binary.BigEndian.Uint32(v[:4]);a.VendorID=&x;a.State=Unsupported}
  default:
   a.State=Unsupported // includes credentials, user name, keys and authenticators
  }
  r.Attributes=append(r.Attributes,a);r.State=mergeState(r.State,a.State)
 }
 return r
}
