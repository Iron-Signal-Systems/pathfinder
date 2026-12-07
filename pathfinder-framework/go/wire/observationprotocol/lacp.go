package observationprotocol
import("encoding/binary";"net")
type SlowProtocol struct{
 State DecodeState `json:"state"`
 Subtype *uint8 `json:"subtype,omitempty"`
 Version *uint8 `json:"version,omitempty"`
 TLVs []LACPTLV `json:"tlvs,omitempty"`
}
type LACPTLV struct{
 Type uint8 `json:"type"`
 Length uint8 `json:"length"`
 State DecodeState `json:"state"`
 Participant *LACPParticipant `json:"participant,omitempty"`
 CollectorMaxDelay *uint16 `json:"collector_max_delay,omitempty"`
}
type LACPParticipant struct{
 SystemPriority uint16 `json:"system_priority"`
 SystemMAC string `json:"system_mac"`
 Key uint16 `json:"key"`
 PortPriority uint16 `json:"port_priority"`
 Port uint16 `json:"port"`
 State uint8 `json:"state"`
}
func DecodeSlowProtocol(p []byte)SlowProtocol{
 r:=SlowProtocol{State:Truncated}
 if len(p)==0{return r};s:=p[0];r.Subtype=&s
 if len(p)<2{return r};v:=p[1];r.Version=&v
 if s!=1||v!=1{r.State=Unsupported;return r}
 p=p[2:];r.State=Complete;expected:=uint8(1)
 for len(p)>0{
  if len(p)<2{r.State=mergeState(r.State,Truncated);return r}
  t:=LACPTLV{Type:p[0],Length:p[1],State:Complete};n:=int(t.Length)
  if t.Type==0{
   if n!=0||expected!=4{t.State=Malformed;r.State=Malformed}
   r.TLVs=append(r.TLVs,t);return r
  }
  if n<2{t.State=Malformed;r.TLVs=append(r.TLVs,t);r.State=Malformed;return r}
  if n>len(p){t.State=Truncated;r.TLVs=append(r.TLVs,t);r.State=mergeState(r.State,t.State);return r}
  q:=p[:n];p=p[n:]
  if t.Type!=expected{r.State=Malformed}else{expected++}
  switch t.Type{
  case 1,2:
   if n!=20{t.State=Malformed}else{t.Participant=&LACPParticipant{SystemPriority:binary.BigEndian.Uint16(q[2:4]),SystemMAC:net.HardwareAddr(q[4:10]).String(),Key:binary.BigEndian.Uint16(q[10:12]),PortPriority:binary.BigEndian.Uint16(q[12:14]),Port:binary.BigEndian.Uint16(q[14:16]),State:q[16]}}
  case 3:
   if n!=16{t.State=Malformed}else{x:=binary.BigEndian.Uint16(q[2:4]);t.CollectorMaxDelay=&x}
  default:t.State=Unsupported
  }
  r.TLVs=append(r.TLVs,t);r.State=mergeState(r.State,t.State)
 }
 r.State=mergeState(r.State,Truncated);return r
}
