package observationprotocol
import "encoding/binary"

// EAPOL retains framing and EAP method/status metadata. No EAP method data,
// passwords, challenges, responses, keys or EAP identity text are retained
// by this initial parser. Identity extraction is a separate policy decision.
type EAPOL struct {
 State DecodeState `json:"state"`
 Version *uint8 `json:"version,omitempty"`
 PacketType *uint8 `json:"packet_type,omitempty"`
 BodyLength *uint16 `json:"body_length,omitempty"`
 EAP *EAPHeader `json:"eap,omitempty"`
 KeyDescriptorType *uint8 `json:"key_descriptor_type,omitempty"`
}
type EAPHeader struct {
 Code uint8 `json:"code"`
 Identifier uint8 `json:"identifier"`
 Length uint16 `json:"length"`
 Method *uint8 `json:"method,omitempty"`
 ExpandedVendorID *uint32 `json:"expanded_vendor_id,omitempty"`
 ExpandedVendorType *uint32 `json:"expanded_vendor_type,omitempty"`
 IdentityLength *uint16 `json:"identity_length,omitempty"`
}
// DecodeEAPOL consumes the Ethernet payload selected by EtherType 0x888e.
func DecodeEAPOL(p []byte) EAPOL{
 r:=EAPOL{State:Truncated}
 if len(p)<4{return r}
 v,t,n:=p[0],p[1],binary.BigEndian.Uint16(p[2:4]);r.Version=&v;r.PacketType=&t;r.BodyLength=&n
 if len(p)-4<int(n){return r}
 p=p[4:4+int(n)]
 if v<1||v>3{r.State=Unsupported;return r}
 r.State=Complete
 switch t{
 case 0:
  if len(p)<4{r.State=Malformed;return r}
  h:=&EAPHeader{Code:p[0],Identifier:p[1],Length:binary.BigEndian.Uint16(p[2:4])};r.EAP=h
  if h.Length<4||int(h.Length)>len(p){r.State=Malformed;return r}
  p=p[:int(h.Length)]
  switch h.Code{
  case 1,2:
   if len(p)<5{r.State=Malformed;return r};m:=p[4];h.Method=&m
   if m==1{x:=uint16(len(p)-5);h.IdentityLength=&x}
   if m==254{
    if len(p)<12{r.State=Malformed;return r}
    id:=uint32(p[5])<<16|uint32(p[6])<<8|uint32(p[7]);typ:=binary.BigEndian.Uint32(p[8:12]);h.ExpandedVendorID=&id;h.ExpandedVendorType=&typ
   }
  case 3,4:
   if h.Length!=4{r.State=Malformed}
  default:r.State=Unsupported
  }
 case 1,2:
  if n!=0{r.State=Malformed}
 case 3:
  if n==0{r.State=Malformed;return r}
  d:=p[0];r.KeyDescriptorType=&d;r.State=Unsupported // key body intentionally excluded
 default:r.State=Unsupported
 }
 return r
}
