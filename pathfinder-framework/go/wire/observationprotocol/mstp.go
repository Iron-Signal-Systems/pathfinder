package observationprotocol
import("encoding/binary";"encoding/hex")
type MSTP struct{
 Version3Length uint16 `json:"version3_length"`
 FormatSelector uint8 `json:"format_selector"`
 ConfigurationNameHex string `json:"configuration_name_hex"`
 Revision uint16 `json:"revision"`
 DigestHex string `json:"digest_hex"`
 InternalRootPathCost uint32 `json:"internal_root_path_cost"`
 CISTBridge BridgeID `json:"cist_bridge"`
 RemainingHops uint8 `json:"remaining_hops"`
 Instances []MSTPInstance `json:"instances"`
}
type MSTPInstance struct{
 Flags uint8 `json:"flags"`
 RegionalRoot BridgeID `json:"regional_root"`
 InternalRootPathCost uint32 `json:"internal_root_path_cost"`
 BridgePriority uint8 `json:"bridge_priority"`
 PortPriority uint8 `json:"port_priority"`
 RemainingHops uint8 `json:"remaining_hops"`
}
func decodeMSTP(p []byte)(*MSTP,DecodeState){
 if len(p)<2{return nil,Truncated}
 n:=int(binary.BigEndian.Uint16(p[:2]));p=p[2:]
 if n<64||(n-64)%16!=0||n>64+64*16{return nil,Malformed}
 if len(p)<n{return nil,Truncated}
 m:=&MSTP{Version3Length:uint16(n),FormatSelector:p[0],ConfigurationNameHex:hex.EncodeToString(p[1:33]),Revision:binary.BigEndian.Uint16(p[33:35]),DigestHex:hex.EncodeToString(p[35:51]),InternalRootPathCost:binary.BigEndian.Uint32(p[51:55]),CISTBridge:decodeBridgeID(p[55:63]),RemainingHops:p[63],Instances:[]MSTPInstance{}}
 for i:=64;i<n;i+=16{v:=p[i:i+16];m.Instances=append(m.Instances,MSTPInstance{Flags:v[0],RegionalRoot:decodeBridgeID(v[1:9]),InternalRootPathCost:binary.BigEndian.Uint32(v[9:13]),BridgePriority:v[13],PortPriority:v[14],RemainingHops:v[15]})}
 if len(p)!=n||m.FormatSelector!=0{return m,Unsupported}
 return m,Complete
}
