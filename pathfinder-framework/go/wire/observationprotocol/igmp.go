package observationprotocol
import "encoding/binary"
type IGMP struct{
 State DecodeState `json:"state"`
 Type *uint8 `json:"type,omitempty"`
 Code *uint8 `json:"code,omitempty"`
 Checksum *uint16 `json:"checksum,omitempty"`
 Group *string `json:"group,omitempty"`
 QueryFlags *uint8 `json:"query_flags,omitempty"`
 QueryIntervalCode *uint8 `json:"query_interval_code,omitempty"`
 Sources []string `json:"sources,omitempty"`
 Groups []IGMPGroup `json:"groups,omitempty"`
}
type IGMPGroup struct{
 Type uint8 `json:"type"`
 Address string `json:"address"`
 AuxiliaryWords uint8 `json:"auxiliary_words"`
 Sources []string `json:"sources"`
}
func DecodeIGMP(p []byte)IGMP{
 r:=IGMP{State:Truncated}
 if len(p)<4{return r}
 t,c,s:=p[0],p[1],binary.BigEndian.Uint16(p[2:4]);r.Type=&t;r.Code=&c;r.Checksum=&s
 if len(p)<8{return r}
 r.State=Complete
 switch t{
 case 0x11,0x12,0x16,0x17:
  g:=ipString(p[4:8]);r.Group=&g
  if t!=0x11||len(p)==8{if len(p)!=8{r.State=Unsupported};return r}
  if len(p)<12{r.State=Truncated;return r}
  f,q:=p[8],p[9];r.QueryFlags=&f;r.QueryIntervalCode=&q
  n:=int(binary.BigEndian.Uint16(p[10:12]))
  if n>(len(p)-12)/4{r.State=Truncated;return r}
  for i:=0;i<n;i++{r.Sources=append(r.Sources,ipString(p[12+4*i:16+4*i]))}
  if len(p)!=12+4*n{r.State=Unsupported}
 case 0x22:
  count:=int(binary.BigEndian.Uint16(p[6:8]));p=p[8:]
  for i:=0;i<count;i++{
   if len(p)<8{r.State=mergeState(r.State,Truncated);return r}
   n:=int(binary.BigEndian.Uint16(p[2:4]));aux:=int(p[1]);size:=8+4*n+4*aux
   if size>len(p){r.State=mergeState(r.State,Truncated);return r}
   g:=IGMPGroup{Type:p[0],AuxiliaryWords:p[1],Address:ipString(p[4:8]),Sources:[]string{}}
   for j:=0;j<n;j++{g.Sources=append(g.Sources,ipString(p[8+4*j:12+4*j]))}
   r.Groups=append(r.Groups,g)
   if g.Type<1||g.Type>6||aux!=0{r.State=mergeState(r.State,Unsupported)}
   p=p[size:]
  }
  if len(p)!=0{r.State=mergeState(r.State,Malformed)}
 default:r.State=Unsupported
 }
 return r
}
