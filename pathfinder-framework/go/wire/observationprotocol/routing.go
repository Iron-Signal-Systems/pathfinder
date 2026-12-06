package observationprotocol
import "encoding/binary"

type EIGRP struct{
 State DecodeState `json:"state"`
 Header *EIGRPHeader `json:"header,omitempty"`
 TLVs []EIGRPTLV `json:"tlvs"`
}
type EIGRPHeader struct{
 Version uint8 `json:"version"`
 Opcode uint8 `json:"opcode"`
 Checksum uint16 `json:"checksum"`
 Flags uint32 `json:"flags"`
 Sequence uint32 `json:"sequence"`
 Acknowledgment uint32 `json:"acknowledgment"`
 VirtualRouterID uint16 `json:"virtual_router_id"`
 AutonomousSystem uint16 `json:"autonomous_system"`
}
type EIGRPTLV struct{
 Type uint16 `json:"type"`
 Length uint16 `json:"length"`
 State DecodeState `json:"state"`
 MetricCoefficients []uint8 `json:"metric_coefficients,omitempty"`
 HoldSeconds *uint16 `json:"hold_seconds,omitempty"`
 SoftwareVersion []uint8 `json:"software_version,omitempty"`
 MulticastSequence *uint32 `json:"multicast_sequence,omitempty"`
}
func DecodeEIGRP(p []byte)EIGRP{
 r:=EIGRP{State:Truncated,TLVs:[]EIGRPTLV{}}
 if len(p)<20{return r}
 r.Header=&EIGRPHeader{Version:p[0],Opcode:p[1],Checksum:binary.BigEndian.Uint16(p[2:4]),Flags:binary.BigEndian.Uint32(p[4:8]),Sequence:binary.BigEndian.Uint32(p[8:12]),Acknowledgment:binary.BigEndian.Uint32(p[12:16]),VirtualRouterID:binary.BigEndian.Uint16(p[16:18]),AutonomousSystem:binary.BigEndian.Uint16(p[18:20])}
 if p[0]!=2{r.State=Unsupported;return r}
 r.State=Complete;p=p[20:]
 for len(p)>0{
  if len(p)<4{r.State=mergeState(r.State,Truncated);return r}
  o:=EIGRPTLV{Type:binary.BigEndian.Uint16(p[:2]),Length:binary.BigEndian.Uint16(p[2:4]),State:Complete}
  n:=int(o.Length)
  if n<4{o.State=Malformed;r.TLVs=append(r.TLVs,o);r.State=Malformed;return r}
  if n>len(p){o.State=Truncated;r.TLVs=append(r.TLVs,o);r.State=mergeState(r.State,o.State);return r}
  v:=p[4:n];p=p[n:]
  switch o.Type{
  case 1:
   if len(v)!=8{o.State=Malformed}else{o.MetricCoefficients=append([]uint8{},v[:6]...);x:=binary.BigEndian.Uint16(v[6:]);o.HoldSeconds=&x}
  case 4:
   if len(v)!=4{o.State=Malformed}else{o.SoftwareVersion=append([]uint8{},v...)}
  case 5:
   if len(v)!=4{o.State=Malformed}else{x:=binary.BigEndian.Uint32(v);o.MulticastSequence=&x}
  default:o.State=Unsupported // route TLVs, authentication and other extensions
  }
  r.TLVs=append(r.TLVs,o);r.State=mergeState(r.State,o.State)
 }
 return r
}

type OSPF struct{
 State DecodeState `json:"state"`
 Header *OSPFHeader `json:"header,omitempty"`
 Hello *OSPFHello `json:"hello,omitempty"`
}
type OSPFHeader struct{
 Version uint8 `json:"version"`
 Type uint8 `json:"type"`
 Length uint16 `json:"length"`
 RouterID string `json:"router_id"`
 AreaID string `json:"area_id"`
 Checksum uint16 `json:"checksum"`
 AuthenticationType *uint16 `json:"authentication_type,omitempty"`
 InstanceID *uint8 `json:"instance_id,omitempty"`
}
type OSPFHello struct{
 NetworkMask *string `json:"network_mask,omitempty"`
 InterfaceID *uint32 `json:"interface_id,omitempty"`
 HelloInterval uint16 `json:"hello_interval"`
 DeadInterval uint32 `json:"dead_interval"`
 Options uint32 `json:"options"`
 Priority uint8 `json:"priority"`
 DesignatedRouter string `json:"designated_router"`
 BackupDesignatedRouter string `json:"backup_designated_router"`
 Neighbors []string `json:"neighbors"`
}
func DecodeOSPF(p []byte)OSPF{
 r:=OSPF{State:Truncated}
 if len(p)<14{return r}
 h:=&OSPFHeader{Version:p[0],Type:p[1],Length:binary.BigEndian.Uint16(p[2:4]),RouterID:ipString(p[4:8]),AreaID:ipString(p[8:12]),Checksum:binary.BigEndian.Uint16(p[12:14])};r.Header=h
 size:=24
 switch h.Version{case 2:case 3:size=16;default:r.State=Unsupported;return r}
 if int(h.Length)<size{r.State=Malformed;return r}
 if len(p)<size{return r}
 if h.Version==2{x:=binary.BigEndian.Uint16(p[14:16]);h.AuthenticationType=&x}else{x:=p[14];h.InstanceID=&x}
 if len(p)<int(h.Length){return r}
 p=p[size:int(h.Length)]
 if h.Type!=1{r.State=Unsupported;return r}
 if len(p)<20||(len(p)-20)%4!=0{r.State=Malformed;return r}
 a:=&OSPFHello{DesignatedRouter:ipString(p[12:16]),BackupDesignatedRouter:ipString(p[16:20]),Neighbors:[]string{}}
 if h.Version==2{s:=ipString(p[:4]);a.NetworkMask=&s;a.HelloInterval=binary.BigEndian.Uint16(p[4:6]);a.Options=uint32(p[6]);a.Priority=p[7];a.DeadInterval=binary.BigEndian.Uint32(p[8:12])}else{x:=binary.BigEndian.Uint32(p[:4]);a.InterfaceID=&x;a.Priority=p[4];a.Options=uint32(p[5])<<16|uint32(p[6])<<8|uint32(p[7]);a.HelloInterval=binary.BigEndian.Uint16(p[8:10]);a.DeadInterval=uint32(binary.BigEndian.Uint16(p[10:12]))}
 for i:=20;i<len(p);i+=4{a.Neighbors=append(a.Neighbors,ipString(p[i:i+4]))}
 r.Hello=a;r.State=Complete;return r
}
