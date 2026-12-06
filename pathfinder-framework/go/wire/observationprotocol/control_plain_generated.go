// Code generated from the typed control JSON roster. Strict compact ASCII
// subset; uncommon escaped/non-ASCII strings use the V7 reference oracle.
package observationprotocol
import("bytes";"strconv";"encoding/base64")

type plainControlDecoder struct{raw []byte;pos,depth int;bad bool}
func(p *plainControlDecoder) take(s string)bool{
 if p.bad||!bytes.HasPrefix(p.raw[p.pos:],[]byte(s)){return false}
 p.pos+=len(s);return true
}
func(p *plainControlDecoder) need(s string){if !p.take(s){p.bad=true}}
func(p *plainControlDecoder) field(first *bool,key string,optional bool)bool{
 if p.bad{return false}
 start:=p.pos
 if !*first&&!p.take(","){if !optional{p.bad=true};return false}
 if !p.take(key){p.pos=start;if !optional{p.bad=true};return false}
 *first=false;return true
}
func(p *plainControlDecoder) str()string{
 if !p.take("\""){p.bad=true;return ""}
 start:=p.pos
 for p.pos<len(p.raw){
  c:=p.raw[p.pos]
  if c=='"'{v:=string(p.raw[start:p.pos]);p.pos++;return v}
  if c<0x20||c>=0x80||c=='\\'||c=='<'||c=='>'||c=='&'{p.bad=true;return ""}
  p.pos++
 }
 p.bad=true;return ""
}
func(p *plainControlDecoder) unsigned(bits int)uint64{
 if p.bad{return 0}
 start:=p.pos
 if p.pos==len(p.raw)||p.raw[p.pos]<'0'||p.raw[p.pos]>'9'{p.bad=true;return 0}
 for p.pos<len(p.raw)&&p.raw[p.pos]>='0'&&p.raw[p.pos]<='9'{p.pos++}
 if p.pos-start>1&&p.raw[start]=='0'{p.bad=true;return 0}
 v,err:=strconv.ParseUint(string(p.raw[start:p.pos]),10,bits);if err!=nil{p.bad=true};return v
}
func(p *plainControlDecoder) boolean()bool{
 if p.take("true"){return true};if p.take("false"){return false};p.bad=true;return false
}
func(p *plainControlDecoder) bytes()[]byte{
 if p.take("null"){return nil}
 s:=p.str();if p.bad{return nil}
 b,err:=base64.StdEncoding.Strict().DecodeString(s)
 if err!=nil||base64.StdEncoding.EncodeToString(b)!=s{p.bad=true;return nil}
 return b
}
func plainControlSlice[T any](p *plainControlDecoder,read func()T)[]T{
 if p.take("null"){return nil}
 p.need("[");if p.bad{return nil}
 out:=[]T{}
 if p.take("]"){return out}
 for !p.bad{
  v:=read();if p.bad{return nil};out=append(out,v)
  if p.take("]"){return out};p.need(",")
 }
 return nil
}

// DecodePlainControl consumes exactly one control object prefix. It never
// accepts unknown, reordered, duplicate or noncanonical field spellings.
// Bound recursion independently of the fallback JSON depth preflight.
func DecodePlainControl(raw []byte)(ControlEvidence,int,bool){
 if len(raw)==0||len(raw)>4<<20{return ControlEvidence{},0,false}
 p:=plainControlDecoder{raw:raw};v:=p.readControlEvidence()
 return v,p.pos,!p.bad
}

func(p *plainControlDecoder) readBridgeID()(BridgeID){
 var v BridgeID
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"priority_system_id\":",false){v.PrioritySystemID=uint16(p.unsigned(16))}
 if p.field(&first,"\"mac\":",false){v.MAC=p.str()}
 p.need("}");return v
}

func(p *plainControlDecoder) readBPDUHeader()(BPDUHeader){
 var v BPDUHeader
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"protocol_id\":",false){v.ProtocolID=uint16(p.unsigned(16))}
 if p.field(&first,"\"version\":",false){v.Version=uint8(p.unsigned(8))}
 if p.field(&first,"\"type\":",false){v.Type=uint8(p.unsigned(8))}
 p.need("}");return v
}

func(p *plainControlDecoder) readBPDUConfiguration()(BPDUConfiguration){
 var v BPDUConfiguration
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"flags\":",false){v.Flags=uint8(p.unsigned(8))}
 if p.field(&first,"\"root\":",false){v.Root=p.readBridgeID()}
 if p.field(&first,"\"root_path_cost\":",false){v.RootPathCost=uint32(p.unsigned(32))}
 if p.field(&first,"\"bridge\":",false){v.Bridge=p.readBridgeID()}
 if p.field(&first,"\"port_id\":",false){v.PortID=uint16(p.unsigned(16))}
 if p.field(&first,"\"message_age_256s\":",false){v.MessageAge=uint16(p.unsigned(16))}
 if p.field(&first,"\"max_age_256s\":",false){v.MaxAge=uint16(p.unsigned(16))}
 if p.field(&first,"\"hello_time_256s\":",false){v.HelloTime=uint16(p.unsigned(16))}
 if p.field(&first,"\"forward_delay_256s\":",false){v.ForwardDelay=uint16(p.unsigned(16))}
 p.need("}");return v
}

func(p *plainControlDecoder) readSpanningTree()(SpanningTree){
 var v SpanningTree
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"encapsulation\":",false){v.Encapsulation=p.str()}
 if p.field(&first,"\"state\":",false){v.State=DecodeState(p.str())}
 if p.field(&first,"\"header\":",true){x:=p.readBPDUHeader();v.Header=&x}
 if p.field(&first,"\"configuration\":",true){x:=p.readBPDUConfiguration();v.Configuration=&x}
 if p.field(&first,"\"version1_length\":",true){x:=uint8(p.unsigned(8));v.Version1Length=&x}
 if p.field(&first,"\"mstp\":",true){x:=p.readMSTP();v.MSTP=&x}
 if p.field(&first,"\"originating_vlan\":",true){x:=uint16(p.unsigned(16));v.OriginatingVLAN=&x}
 p.need("}");return v
}

func(p *plainControlDecoder) readMSTP()(MSTP){
 var v MSTP
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"version3_length\":",false){v.Version3Length=uint16(p.unsigned(16))}
 if p.field(&first,"\"format_selector\":",false){v.FormatSelector=uint8(p.unsigned(8))}
 if p.field(&first,"\"configuration_name_hex\":",false){v.ConfigurationNameHex=p.str()}
 if p.field(&first,"\"revision\":",false){v.Revision=uint16(p.unsigned(16))}
 if p.field(&first,"\"digest_hex\":",false){v.DigestHex=p.str()}
 if p.field(&first,"\"internal_root_path_cost\":",false){v.InternalRootPathCost=uint32(p.unsigned(32))}
 if p.field(&first,"\"cist_bridge\":",false){v.CISTBridge=p.readBridgeID()}
 if p.field(&first,"\"remaining_hops\":",false){v.RemainingHops=uint8(p.unsigned(8))}
 if p.field(&first,"\"instances\":",false){v.Instances=plainControlSlice(p,func() MSTPInstance{return p.readMSTPInstance()})}
 p.need("}");return v
}

func(p *plainControlDecoder) readMSTPInstance()(MSTPInstance){
 var v MSTPInstance
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"flags\":",false){v.Flags=uint8(p.unsigned(8))}
 if p.field(&first,"\"regional_root\":",false){v.RegionalRoot=p.readBridgeID()}
 if p.field(&first,"\"internal_root_path_cost\":",false){v.InternalRootPathCost=uint32(p.unsigned(32))}
 if p.field(&first,"\"bridge_priority\":",false){v.BridgePriority=uint8(p.unsigned(8))}
 if p.field(&first,"\"port_priority\":",false){v.PortPriority=uint8(p.unsigned(8))}
 if p.field(&first,"\"remaining_hops\":",false){v.RemainingHops=uint8(p.unsigned(8))}
 p.need("}");return v
}

func(p *plainControlDecoder) readCDP()(CDP){
 var v CDP
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"state\":",false){v.State=DecodeState(p.str())}
 if p.field(&first,"\"header\":",true){x:=p.readCDPHeader();v.Header=&x}
 if p.field(&first,"\"tlvs\":",false){v.TLVs=plainControlSlice(p,func() CDPTLV{return p.readCDPTLV()})}
 p.need("}");return v
}

func(p *plainControlDecoder) readCDPHeader()(CDPHeader){
 var v CDPHeader
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"version\":",false){v.Version=uint8(p.unsigned(8))}
 if p.field(&first,"\"ttl_seconds\":",false){v.TTLSeconds=uint8(p.unsigned(8))}
 if p.field(&first,"\"checksum\":",false){v.Checksum=uint16(p.unsigned(16))}
 p.need("}");return v
}

func(p *plainControlDecoder) readCDPTLV()(CDPTLV){
 var v CDPTLV
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"type\":",false){v.Type=uint16(p.unsigned(16))}
 if p.field(&first,"\"length\":",false){v.Length=uint16(p.unsigned(16))}
 if p.field(&first,"\"state\":",false){v.State=DecodeState(p.str())}
 if p.field(&first,"\"text\":",true){x:=p.str();v.Text=&x}
 if p.field(&first,"\"text_hex\":",true){x:=p.str();v.TextHex=&x}
 if p.field(&first,"\"capabilities\":",true){x:=uint32(p.unsigned(32));v.Capabilities=&x}
 if p.field(&first,"\"native_vlan\":",true){x:=uint16(p.unsigned(16));v.NativeVLAN=&x}
 if p.field(&first,"\"duplex\":",true){x:=uint8(p.unsigned(8));v.Duplex=&x}
 if p.field(&first,"\"mtu\":",true){x:=uint32(p.unsigned(32));v.MTU=&x}
 if p.field(&first,"\"address_count\":",true){x:=uint32(p.unsigned(32));v.AddressCount=&x}
 if p.field(&first,"\"addresses\":",true){v.Addresses=plainControlSlice(p,func() CDPAddress{return p.readCDPAddress()});if len(v.Addresses)==0{p.bad=true}}
 p.need("}");return v
}

func(p *plainControlDecoder) readCDPAddress()(CDPAddress){
 var v CDPAddress
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"protocol_type\":",false){v.ProtocolType=uint8(p.unsigned(8))}
 if p.field(&first,"\"protocol_hex\":",false){v.ProtocolHex=p.str()}
 if p.field(&first,"\"address_length\":",false){v.AddressLength=uint16(p.unsigned(16))}
 if p.field(&first,"\"ip\":",true){x:=p.str();v.IP=&x}
 if p.field(&first,"\"state\":",false){v.State=DecodeState(p.str())}
 p.need("}");return v
}

func(p *plainControlDecoder) readLLDP()(LLDP){
 var v LLDP
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"state\":",false){v.State=DecodeState(p.str())}
 if p.field(&first,"\"tlvs\":",false){v.TLVs=plainControlSlice(p,func() LLDPTLV{return p.readLLDPTLV()})}
 p.need("}");return v
}

func(p *plainControlDecoder) readLLDPTLV()(LLDPTLV){
 var v LLDPTLV
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"type\":",false){v.Type=uint8(p.unsigned(8))}
 if p.field(&first,"\"length\":",false){v.Length=uint16(p.unsigned(16))}
 if p.field(&first,"\"state\":",false){v.State=DecodeState(p.str())}
 if p.field(&first,"\"identifier\":",true){x:=p.readLLDPIdentifier();v.Identifier=&x}
 if p.field(&first,"\"text\":",true){x:=p.str();v.Text=&x}
 if p.field(&first,"\"text_hex\":",true){x:=p.str();v.TextHex=&x}
 if p.field(&first,"\"ttl_seconds\":",true){x:=uint16(p.unsigned(16));v.TTLSeconds=&x}
 if p.field(&first,"\"capabilities\":",true){x:=p.readLLDPCapabilities();v.Capabilities=&x}
 if p.field(&first,"\"management\":",true){x:=p.readLLDPManagement();v.Management=&x}
 if p.field(&first,"\"organization\":",true){x:=p.readLLDPOrganization();v.Organization=&x}
 p.need("}");return v
}

func(p *plainControlDecoder) readLLDPIdentifier()(LLDPIdentifier){
 var v LLDPIdentifier
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"subtype\":",false){v.Subtype=uint8(p.unsigned(8))}
 if p.field(&first,"\"value_hex\":",false){v.ValueHex=p.str()}
 if p.field(&first,"\"mac\":",true){x:=p.str();v.MAC=&x}
 if p.field(&first,"\"ip\":",true){x:=p.str();v.IP=&x}
 if p.field(&first,"\"text\":",true){x:=p.str();v.Text=&x}
 p.need("}");return v
}

func(p *plainControlDecoder) readLLDPCapabilities()(LLDPCapabilities){
 var v LLDPCapabilities
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"supported\":",false){v.Supported=uint16(p.unsigned(16))}
 if p.field(&first,"\"enabled\":",false){v.Enabled=uint16(p.unsigned(16))}
 p.need("}");return v
}

func(p *plainControlDecoder) readLLDPManagement()(LLDPManagement){
 var v LLDPManagement
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"address_family\":",false){v.AddressFamily=uint8(p.unsigned(8))}
 if p.field(&first,"\"address_hex\":",false){v.AddressHex=p.str()}
 if p.field(&first,"\"ip\":",true){x:=p.str();v.IP=&x}
 if p.field(&first,"\"interface_subtype\":",false){v.InterfaceSubtype=uint8(p.unsigned(8))}
 if p.field(&first,"\"interface_number\":",false){v.InterfaceNumber=uint32(p.unsigned(32))}
 if p.field(&first,"\"oid_hex\":",false){v.OIDHex=p.str()}
 p.need("}");return v
}

func(p *plainControlDecoder) readLLDPOrganization()(LLDPOrganization){
 var v LLDPOrganization
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"oui\":",false){v.OUI=uint32(p.unsigned(32))}
 if p.field(&first,"\"subtype\":",false){v.Subtype=uint8(p.unsigned(8))}
 if p.field(&first,"\"port_vlan\":",true){x:=uint16(p.unsigned(16));v.PortVLAN=&x}
 if p.field(&first,"\"med_capabilities\":",true){x:=uint16(p.unsigned(16));v.MEDCapabilities=&x}
 if p.field(&first,"\"med_device_class\":",true){x:=uint8(p.unsigned(8));v.MEDDeviceClass=&x}
 if p.field(&first,"\"med_policy\":",true){x:=p.readLLDPMEDPolicy();v.MEDPolicy=&x}
 p.need("}");return v
}

func(p *plainControlDecoder) readLLDPMEDPolicy()(LLDPMEDPolicy){
 var v LLDPMEDPolicy
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"application\":",false){v.Application=uint8(p.unsigned(8))}
 if p.field(&first,"\"unknown\":",false){v.Unknown=p.boolean()}
 if p.field(&first,"\"tagged\":",false){v.Tagged=p.boolean()}
 if p.field(&first,"\"reserved\":",false){v.Reserved=p.boolean()}
 if p.field(&first,"\"vlan\":",false){v.VLAN=uint16(p.unsigned(16))}
 if p.field(&first,"\"priority\":",false){v.Priority=uint8(p.unsigned(8))}
 if p.field(&first,"\"dscp\":",false){v.DSCP=uint8(p.unsigned(8))}
 p.need("}");return v
}

func(p *plainControlDecoder) readDHCPv4()(DHCPv4){
 var v DHCPv4
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"state\":",false){v.State=DecodeState(p.str())}
 if p.field(&first,"\"header\":",true){x:=p.readDHCPv4Header();v.Header=&x}
 if p.field(&first,"\"options\":",false){v.Options=plainControlSlice(p,func() DHCPv4Option{return p.readDHCPv4Option()})}
 p.need("}");return v
}

func(p *plainControlDecoder) readDHCPv4Header()(DHCPv4Header){
 var v DHCPv4Header
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"operation\":",false){v.Operation=uint8(p.unsigned(8))}
 if p.field(&first,"\"hardware_type\":",false){v.HardwareType=uint8(p.unsigned(8))}
 if p.field(&first,"\"hardware_length\":",false){v.HardwareLength=uint8(p.unsigned(8))}
 if p.field(&first,"\"hops\":",false){v.Hops=uint8(p.unsigned(8))}
 if p.field(&first,"\"transaction_id\":",false){v.TransactionID=uint32(p.unsigned(32))}
 if p.field(&first,"\"seconds\":",false){v.Seconds=uint16(p.unsigned(16))}
 if p.field(&first,"\"flags\":",false){v.Flags=uint16(p.unsigned(16))}
 if p.field(&first,"\"client_ip\":",false){v.ClientIP=p.str()}
 if p.field(&first,"\"your_ip\":",false){v.YourIP=p.str()}
 if p.field(&first,"\"server_ip\":",false){v.ServerIP=p.str()}
 if p.field(&first,"\"relay_ip\":",false){v.RelayIP=p.str()}
 if p.field(&first,"\"hardware_address_hex\":",false){v.HardwareAddressHex=p.str()}
 p.need("}");return v
}

func(p *plainControlDecoder) readDHCPv4Option()(DHCPv4Option){
 var v DHCPv4Option
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"area\":",false){v.Area=p.str()}
 if p.field(&first,"\"code\":",false){v.Code=uint8(p.unsigned(8))}
 if p.field(&first,"\"length\":",false){v.Length=uint8(p.unsigned(8))}
 if p.field(&first,"\"state\":",false){v.State=DecodeState(p.str())}
 if p.field(&first,"\"number\":",true){x:=uint32(p.unsigned(32));v.Number=&x}
 if p.field(&first,"\"addresses\":",true){v.Addresses=plainControlSlice(p,func() string{return p.str()});if len(v.Addresses)==0{p.bad=true}}
 if p.field(&first,"\"text\":",true){x:=p.str();v.Text=&x}
 if p.field(&first,"\"text_hex\":",true){x:=p.str();v.TextHex=&x}
 if p.field(&first,"\"identifier_hex\":",true){x:=p.str();v.IdentifierHex=&x}
 if p.field(&first,"\"requested_options\":",true){v.RequestedOptions=p.bytes();if len(v.RequestedOptions)==0{p.bad=true}}
 p.need("}");return v
}

func(p *plainControlDecoder) readDHCPv6()(DHCPv6){
 var v DHCPv6
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"state\":",false){v.State=DecodeState(p.str())}
 if p.field(&first,"\"message_type\":",true){x:=uint8(p.unsigned(8));v.MessageType=&x}
 if p.field(&first,"\"transaction_id\":",true){x:=uint32(p.unsigned(32));v.TransactionID=&x}
 if p.field(&first,"\"relay\":",true){x:=p.readDHCPv6Relay();v.Relay=&x}
 if p.field(&first,"\"options\":",false){v.Options=plainControlSlice(p,func() DHCPv6Option{return p.readDHCPv6Option()})}
 p.need("}");return v
}

func(p *plainControlDecoder) readDHCPv6Relay()(DHCPv6Relay){
 var v DHCPv6Relay
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"hop_count\":",false){v.HopCount=uint8(p.unsigned(8))}
 if p.field(&first,"\"link_address\":",false){v.LinkAddress=p.str()}
 if p.field(&first,"\"peer_address\":",false){v.PeerAddress=p.str()}
 p.need("}");return v
}

func(p *plainControlDecoder) readDHCPv6Option()(DHCPv6Option){
 var v DHCPv6Option
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"code\":",false){v.Code=uint16(p.unsigned(16))}
 if p.field(&first,"\"length\":",false){v.Length=uint16(p.unsigned(16))}
 if p.field(&first,"\"state\":",false){v.State=DecodeState(p.str())}
 if p.field(&first,"\"identifier_hex\":",true){x:=p.str();v.IdentifierHex=&x}
 if p.field(&first,"\"iaid\":",true){x:=uint32(p.unsigned(32));v.IAID=&x}
 if p.field(&first,"\"t1\":",true){x:=uint32(p.unsigned(32));v.T1=&x}
 if p.field(&first,"\"t2\":",true){x:=uint32(p.unsigned(32));v.T2=&x}
 if p.field(&first,"\"preferred_lifetime\":",true){x:=uint32(p.unsigned(32));v.PreferredLifetime=&x}
 if p.field(&first,"\"valid_lifetime\":",true){x:=uint32(p.unsigned(32));v.ValidLifetime=&x}
 if p.field(&first,"\"prefix_length\":",true){x:=uint8(p.unsigned(8));v.PrefixLength=&x}
 if p.field(&first,"\"addresses\":",true){v.Addresses=plainControlSlice(p,func() string{return p.str()});if len(v.Addresses)==0{p.bad=true}}
 if p.field(&first,"\"status_code\":",true){x:=uint16(p.unsigned(16));v.StatusCode=&x}
 if p.field(&first,"\"requested_options\":",true){v.RequestedOptions=plainControlSlice(p,func() uint16{return uint16(p.unsigned(16))});if len(v.RequestedOptions)==0{p.bad=true}}
 if p.field(&first,"\"children\":",true){v.Children=plainControlSlice(p,func() DHCPv6Option{return p.readDHCPv6Option()});if len(v.Children)==0{p.bad=true}}
 if p.field(&first,"\"relay_message\":",true){x:=p.readDHCPv6();v.RelayMessage=&x}
 p.need("}");return v
}

func(p *plainControlDecoder) readNeighborDiscovery()(NeighborDiscovery){
 var v NeighborDiscovery
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"state\":",false){v.State=DecodeState(p.str())}
 if p.field(&first,"\"type\":",false){v.Type=uint8(p.unsigned(8))}
 if p.field(&first,"\"code\":",true){x:=uint8(p.unsigned(8));v.Code=&x}
 if p.field(&first,"\"checksum\":",true){x:=uint16(p.unsigned(16));v.Checksum=&x}
 if p.field(&first,"\"reserved\":",true){x:=uint32(p.unsigned(32));v.Reserved=&x}
 if p.field(&first,"\"target\":",true){x:=p.str();v.Target=&x}
 if p.field(&first,"\"destination\":",true){x:=p.str();v.Destination=&x}
 if p.field(&first,"\"router\":",true){x:=p.readNDRouterAdvertisement();v.Router=&x}
 if p.field(&first,"\"advertisement_flags\":",true){x:=uint32(p.unsigned(32));v.AdvertisementFlags=&x}
 if p.field(&first,"\"options\":",false){v.Options=plainControlSlice(p,func() NDOption{return p.readNDOption()})}
 p.need("}");return v
}

func(p *plainControlDecoder) readNDRouterAdvertisement()(NDRouterAdvertisement){
 var v NDRouterAdvertisement
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"current_hop_limit\":",false){v.CurrentHopLimit=uint8(p.unsigned(8))}
 if p.field(&first,"\"flags\":",false){v.Flags=uint8(p.unsigned(8))}
 if p.field(&first,"\"router_lifetime_seconds\":",false){v.RouterLifetimeSeconds=uint16(p.unsigned(16))}
 if p.field(&first,"\"reachable_time_ms\":",false){v.ReachableTimeMS=uint32(p.unsigned(32))}
 if p.field(&first,"\"retrans_timer_ms\":",false){v.RetransTimerMS=uint32(p.unsigned(32))}
 p.need("}");return v
}

func(p *plainControlDecoder) readNDOption()(NDOption){
 var v NDOption
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"type\":",false){v.Type=uint8(p.unsigned(8))}
 if p.field(&first,"\"length_units\":",false){v.LengthUnits=uint8(p.unsigned(8))}
 if p.field(&first,"\"state\":",false){v.State=DecodeState(p.str())}
 if p.field(&first,"\"link_address_hex\":",true){x:=p.str();v.LinkAddressHex=&x}
 if p.field(&first,"\"prefix\":",true){x:=p.str();v.Prefix=&x}
 if p.field(&first,"\"prefix_length\":",true){x:=uint8(p.unsigned(8));v.PrefixLength=&x}
 if p.field(&first,"\"flags\":",true){x:=uint8(p.unsigned(8));v.Flags=&x}
 if p.field(&first,"\"valid_lifetime\":",true){x:=uint32(p.unsigned(32));v.ValidLifetime=&x}
 if p.field(&first,"\"preferred_lifetime\":",true){x:=uint32(p.unsigned(32));v.PreferredLifetime=&x}
 if p.field(&first,"\"lifetime\":",true){x:=uint32(p.unsigned(32));v.Lifetime=&x}
 if p.field(&first,"\"mtu\":",true){x:=uint32(p.unsigned(32));v.MTU=&x}
 if p.field(&first,"\"addresses\":",true){v.Addresses=plainControlSlice(p,func() string{return p.str()});if len(v.Addresses)==0{p.bad=true}}
 if p.field(&first,"\"names\":",true){v.Names=plainControlSlice(p,func() string{return p.str()});if len(v.Names)==0{p.bad=true}}
 p.need("}");return v
}

func(p *plainControlDecoder) readEAPOL()(EAPOL){
 var v EAPOL
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"state\":",false){v.State=DecodeState(p.str())}
 if p.field(&first,"\"version\":",true){x:=uint8(p.unsigned(8));v.Version=&x}
 if p.field(&first,"\"packet_type\":",true){x:=uint8(p.unsigned(8));v.PacketType=&x}
 if p.field(&first,"\"body_length\":",true){x:=uint16(p.unsigned(16));v.BodyLength=&x}
 if p.field(&first,"\"eap\":",true){x:=p.readEAPHeader();v.EAP=&x}
 if p.field(&first,"\"key_descriptor_type\":",true){x:=uint8(p.unsigned(8));v.KeyDescriptorType=&x}
 p.need("}");return v
}

func(p *plainControlDecoder) readEAPHeader()(EAPHeader){
 var v EAPHeader
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"code\":",false){v.Code=uint8(p.unsigned(8))}
 if p.field(&first,"\"identifier\":",false){v.Identifier=uint8(p.unsigned(8))}
 if p.field(&first,"\"length\":",false){v.Length=uint16(p.unsigned(16))}
 if p.field(&first,"\"method\":",true){x:=uint8(p.unsigned(8));v.Method=&x}
 if p.field(&first,"\"expanded_vendor_id\":",true){x:=uint32(p.unsigned(32));v.ExpandedVendorID=&x}
 if p.field(&first,"\"expanded_vendor_type\":",true){x:=uint32(p.unsigned(32));v.ExpandedVendorType=&x}
 if p.field(&first,"\"identity_length\":",true){x:=uint16(p.unsigned(16));v.IdentityLength=&x}
 p.need("}");return v
}

func(p *plainControlDecoder) readRADIUS()(RADIUS){
 var v RADIUS
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"state\":",false){v.State=DecodeState(p.str())}
 if p.field(&first,"\"header\":",true){x:=p.readRADIUSHeader();v.Header=&x}
 if p.field(&first,"\"attributes\":",false){v.Attributes=plainControlSlice(p,func() RADIUSAttribute{return p.readRADIUSAttribute()})}
 p.need("}");return v
}

func(p *plainControlDecoder) readRADIUSHeader()(RADIUSHeader){
 var v RADIUSHeader
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"code\":",false){v.Code=uint8(p.unsigned(8))}
 if p.field(&first,"\"identifier\":",false){v.Identifier=uint8(p.unsigned(8))}
 if p.field(&first,"\"length\":",false){v.Length=uint16(p.unsigned(16))}
 p.need("}");return v
}

func(p *plainControlDecoder) readRADIUSAttribute()(RADIUSAttribute){
 var v RADIUSAttribute
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"type\":",false){v.Type=uint8(p.unsigned(8))}
 if p.field(&first,"\"length\":",false){v.Length=uint8(p.unsigned(8))}
 if p.field(&first,"\"state\":",false){v.State=DecodeState(p.str())}
 if p.field(&first,"\"text\":",true){x:=p.str();v.Text=&x}
 if p.field(&first,"\"text_hex\":",true){x:=p.str();v.TextHex=&x}
 if p.field(&first,"\"number\":",true){x:=uint32(p.unsigned(32));v.Number=&x}
 if p.field(&first,"\"address\":",true){x:=p.str();v.Address=&x}
 if p.field(&first,"\"vendor_id\":",true){x:=uint32(p.unsigned(32));v.VendorID=&x}
 p.need("}");return v
}

func(p *plainControlDecoder) readEIGRP()(EIGRP){
 var v EIGRP
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"state\":",false){v.State=DecodeState(p.str())}
 if p.field(&first,"\"header\":",true){x:=p.readEIGRPHeader();v.Header=&x}
 if p.field(&first,"\"tlvs\":",false){v.TLVs=plainControlSlice(p,func() EIGRPTLV{return p.readEIGRPTLV()})}
 p.need("}");return v
}

func(p *plainControlDecoder) readEIGRPHeader()(EIGRPHeader){
 var v EIGRPHeader
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"version\":",false){v.Version=uint8(p.unsigned(8))}
 if p.field(&first,"\"opcode\":",false){v.Opcode=uint8(p.unsigned(8))}
 if p.field(&first,"\"checksum\":",false){v.Checksum=uint16(p.unsigned(16))}
 if p.field(&first,"\"flags\":",false){v.Flags=uint32(p.unsigned(32))}
 if p.field(&first,"\"sequence\":",false){v.Sequence=uint32(p.unsigned(32))}
 if p.field(&first,"\"acknowledgment\":",false){v.Acknowledgment=uint32(p.unsigned(32))}
 if p.field(&first,"\"virtual_router_id\":",false){v.VirtualRouterID=uint16(p.unsigned(16))}
 if p.field(&first,"\"autonomous_system\":",false){v.AutonomousSystem=uint16(p.unsigned(16))}
 p.need("}");return v
}

func(p *plainControlDecoder) readEIGRPTLV()(EIGRPTLV){
 var v EIGRPTLV
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"type\":",false){v.Type=uint16(p.unsigned(16))}
 if p.field(&first,"\"length\":",false){v.Length=uint16(p.unsigned(16))}
 if p.field(&first,"\"state\":",false){v.State=DecodeState(p.str())}
 if p.field(&first,"\"metric_coefficients\":",true){v.MetricCoefficients=p.bytes();if len(v.MetricCoefficients)==0{p.bad=true}}
 if p.field(&first,"\"hold_seconds\":",true){x:=uint16(p.unsigned(16));v.HoldSeconds=&x}
 if p.field(&first,"\"software_version\":",true){v.SoftwareVersion=p.bytes();if len(v.SoftwareVersion)==0{p.bad=true}}
 if p.field(&first,"\"multicast_sequence\":",true){x:=uint32(p.unsigned(32));v.MulticastSequence=&x}
 p.need("}");return v
}

func(p *plainControlDecoder) readOSPF()(OSPF){
 var v OSPF
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"state\":",false){v.State=DecodeState(p.str())}
 if p.field(&first,"\"header\":",true){x:=p.readOSPFHeader();v.Header=&x}
 if p.field(&first,"\"hello\":",true){x:=p.readOSPFHello();v.Hello=&x}
 p.need("}");return v
}

func(p *plainControlDecoder) readOSPFHeader()(OSPFHeader){
 var v OSPFHeader
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"version\":",false){v.Version=uint8(p.unsigned(8))}
 if p.field(&first,"\"type\":",false){v.Type=uint8(p.unsigned(8))}
 if p.field(&first,"\"length\":",false){v.Length=uint16(p.unsigned(16))}
 if p.field(&first,"\"router_id\":",false){v.RouterID=p.str()}
 if p.field(&first,"\"area_id\":",false){v.AreaID=p.str()}
 if p.field(&first,"\"checksum\":",false){v.Checksum=uint16(p.unsigned(16))}
 if p.field(&first,"\"authentication_type\":",true){x:=uint16(p.unsigned(16));v.AuthenticationType=&x}
 if p.field(&first,"\"instance_id\":",true){x:=uint8(p.unsigned(8));v.InstanceID=&x}
 p.need("}");return v
}

func(p *plainControlDecoder) readOSPFHello()(OSPFHello){
 var v OSPFHello
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"network_mask\":",true){x:=p.str();v.NetworkMask=&x}
 if p.field(&first,"\"interface_id\":",true){x:=uint32(p.unsigned(32));v.InterfaceID=&x}
 if p.field(&first,"\"hello_interval\":",false){v.HelloInterval=uint16(p.unsigned(16))}
 if p.field(&first,"\"dead_interval\":",false){v.DeadInterval=uint32(p.unsigned(32))}
 if p.field(&first,"\"options\":",false){v.Options=uint32(p.unsigned(32))}
 if p.field(&first,"\"priority\":",false){v.Priority=uint8(p.unsigned(8))}
 if p.field(&first,"\"designated_router\":",false){v.DesignatedRouter=p.str()}
 if p.field(&first,"\"backup_designated_router\":",false){v.BackupDesignatedRouter=p.str()}
 if p.field(&first,"\"neighbors\":",false){v.Neighbors=plainControlSlice(p,func() string{return p.str()})}
 p.need("}");return v
}

func(p *plainControlDecoder) readIGMP()(IGMP){
 var v IGMP
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"state\":",false){v.State=DecodeState(p.str())}
 if p.field(&first,"\"type\":",true){x:=uint8(p.unsigned(8));v.Type=&x}
 if p.field(&first,"\"code\":",true){x:=uint8(p.unsigned(8));v.Code=&x}
 if p.field(&first,"\"checksum\":",true){x:=uint16(p.unsigned(16));v.Checksum=&x}
 if p.field(&first,"\"group\":",true){x:=p.str();v.Group=&x}
 if p.field(&first,"\"query_flags\":",true){x:=uint8(p.unsigned(8));v.QueryFlags=&x}
 if p.field(&first,"\"query_interval_code\":",true){x:=uint8(p.unsigned(8));v.QueryIntervalCode=&x}
 if p.field(&first,"\"sources\":",true){v.Sources=plainControlSlice(p,func() string{return p.str()});if len(v.Sources)==0{p.bad=true}}
 if p.field(&first,"\"groups\":",true){v.Groups=plainControlSlice(p,func() IGMPGroup{return p.readIGMPGroup()});if len(v.Groups)==0{p.bad=true}}
 p.need("}");return v
}

func(p *plainControlDecoder) readIGMPGroup()(IGMPGroup){
 var v IGMPGroup
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"type\":",false){v.Type=uint8(p.unsigned(8))}
 if p.field(&first,"\"address\":",false){v.Address=p.str()}
 if p.field(&first,"\"auxiliary_words\":",false){v.AuxiliaryWords=uint8(p.unsigned(8))}
 if p.field(&first,"\"sources\":",false){v.Sources=plainControlSlice(p,func() string{return p.str()})}
 p.need("}");return v
}

func(p *plainControlDecoder) readSlowProtocol()(SlowProtocol){
 var v SlowProtocol
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"state\":",false){v.State=DecodeState(p.str())}
 if p.field(&first,"\"subtype\":",true){x:=uint8(p.unsigned(8));v.Subtype=&x}
 if p.field(&first,"\"version\":",true){x:=uint8(p.unsigned(8));v.Version=&x}
 if p.field(&first,"\"tlvs\":",true){v.TLVs=plainControlSlice(p,func() LACPTLV{return p.readLACPTLV()});if len(v.TLVs)==0{p.bad=true}}
 p.need("}");return v
}

func(p *plainControlDecoder) readLACPTLV()(LACPTLV){
 var v LACPTLV
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"type\":",false){v.Type=uint8(p.unsigned(8))}
 if p.field(&first,"\"length\":",false){v.Length=uint8(p.unsigned(8))}
 if p.field(&first,"\"state\":",false){v.State=DecodeState(p.str())}
 if p.field(&first,"\"participant\":",true){x:=p.readLACPParticipant();v.Participant=&x}
 if p.field(&first,"\"collector_max_delay\":",true){x:=uint16(p.unsigned(16));v.CollectorMaxDelay=&x}
 p.need("}");return v
}

func(p *plainControlDecoder) readLACPParticipant()(LACPParticipant){
 var v LACPParticipant
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"system_priority\":",false){v.SystemPriority=uint16(p.unsigned(16))}
 if p.field(&first,"\"system_mac\":",false){v.SystemMAC=p.str()}
 if p.field(&first,"\"key\":",false){v.Key=uint16(p.unsigned(16))}
 if p.field(&first,"\"port_priority\":",false){v.PortPriority=uint16(p.unsigned(16))}
 if p.field(&first,"\"port\":",false){v.Port=uint16(p.unsigned(16))}
 if p.field(&first,"\"state\":",false){v.State=uint8(p.unsigned(8))}
 p.need("}");return v
}

func(p *plainControlDecoder) readLocalName()(LocalName){
 var v LocalName
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"protocol\":",false){v.Protocol=p.str()}
 if p.field(&first,"\"state\":",false){v.State=DecodeState(p.str())}
 if p.field(&first,"\"header\":",true){x:=p.readLocalNameHeader();v.Header=&x}
 if p.field(&first,"\"questions\":",true){v.Questions=plainControlSlice(p,func() LocalNameQuestion{return p.readLocalNameQuestion()});if len(v.Questions)==0{p.bad=true}}
 if p.field(&first,"\"records\":",true){v.Records=plainControlSlice(p,func() LocalNameRecord{return p.readLocalNameRecord()});if len(v.Records)==0{p.bad=true}}
 p.need("}");return v
}

func(p *plainControlDecoder) readLocalNameHeader()(LocalNameHeader){
 var v LocalNameHeader
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"id\":",false){v.ID=uint16(p.unsigned(16))}
 if p.field(&first,"\"flags\":",false){v.Flags=uint16(p.unsigned(16))}
 if p.field(&first,"\"question_count\":",false){v.QuestionCount=uint16(p.unsigned(16))}
 if p.field(&first,"\"answer_count\":",false){v.AnswerCount=uint16(p.unsigned(16))}
 if p.field(&first,"\"authority_count\":",false){v.AuthorityCount=uint16(p.unsigned(16))}
 if p.field(&first,"\"additional_count\":",false){v.AdditionalCount=uint16(p.unsigned(16))}
 p.need("}");return v
}

func(p *plainControlDecoder) readLocalNameQuestion()(LocalNameQuestion){
 var v LocalNameQuestion
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"name\":",false){v.Name=p.str()}
 if p.field(&first,"\"type\":",false){v.Type=uint16(p.unsigned(16))}
 if p.field(&first,"\"class\":",false){v.Class=uint16(p.unsigned(16))}
 p.need("}");return v
}

func(p *plainControlDecoder) readLocalNameRecord()(LocalNameRecord){
 var v LocalNameRecord
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"section\":",false){v.Section=p.str()}
 if p.field(&first,"\"name\":",false){v.Name=p.str()}
 if p.field(&first,"\"type\":",false){v.Type=uint16(p.unsigned(16))}
 if p.field(&first,"\"class\":",false){v.Class=uint16(p.unsigned(16))}
 if p.field(&first,"\"ttl\":",false){v.TTL=uint32(p.unsigned(32))}
 if p.field(&first,"\"length\":",false){v.Length=uint16(p.unsigned(16))}
 if p.field(&first,"\"state\":",false){v.State=DecodeState(p.str())}
 if p.field(&first,"\"addresses\":",true){v.Addresses=plainControlSlice(p,func() string{return p.str()});if len(v.Addresses)==0{p.bad=true}}
 if p.field(&first,"\"target\":",true){x:=p.str();v.Target=&x}
 if p.field(&first,"\"nb_addresses\":",true){v.NBAddresses=plainControlSlice(p,func() NBAddress{return p.readNBAddress()});if len(v.NBAddresses)==0{p.bad=true}}
 p.need("}");return v
}

func(p *plainControlDecoder) readNBAddress()(NBAddress){
 var v NBAddress
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"flags\":",false){v.Flags=uint16(p.unsigned(16))}
 if p.field(&first,"\"ip\":",false){v.IP=p.str()}
 p.need("}");return v
}

func(p *plainControlDecoder) readVLANTag()(VLANTag){
 var v VLANTag
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"tpid\":",false){v.TPID=uint16(p.unsigned(16))}
 if p.field(&first,"\"tci\":",false){v.TCI=uint16(p.unsigned(16))}
 p.need("}");return v
}

func(p *plainControlDecoder) readIPFragment()(IPFragment){
 var v IPFragment
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"offset_units\":",false){v.OffsetUnits=uint16(p.unsigned(16))}
 if p.field(&first,"\"more\":",false){v.More=p.boolean()}
 if p.field(&first,"\"identification\":",false){v.Identification=uint32(p.unsigned(32))}
 p.need("}");return v
}

func(p *plainControlDecoder) readControlEvidence()(ControlEvidence){
 var v ControlEvidence
 if p.bad||p.depth>=30{p.bad=true;return v};p.depth++;defer func(){p.depth--}()
 p.need("{");first:=true
 if p.field(&first,"\"frame_state\":",true){v.FrameState=DecodeState(p.str());if v.FrameState==""{p.bad=true}}
 if p.field(&first,"\"vlans\":",true){v.VLANs=plainControlSlice(p,func() VLANTag{return p.readVLANTag()});if len(v.VLANs)==0{p.bad=true}}
 if p.field(&first,"\"fragment\":",true){x:=p.readIPFragment();v.Fragment=&x}
 if p.field(&first,"\"spanning_tree\":",true){x:=p.readSpanningTree();v.SpanningTree=&x}
 if p.field(&first,"\"cdp\":",true){x:=p.readCDP();v.CDP=&x}
 if p.field(&first,"\"lldp\":",true){x:=p.readLLDP();v.LLDP=&x}
 if p.field(&first,"\"dhcpv4\":",true){x:=p.readDHCPv4();v.DHCPv4=&x}
 if p.field(&first,"\"dhcpv6\":",true){x:=p.readDHCPv6();v.DHCPv6=&x}
 if p.field(&first,"\"nd\":",true){x:=p.readNeighborDiscovery();v.ND=&x}
 if p.field(&first,"\"eapol\":",true){x:=p.readEAPOL();v.EAPOL=&x}
 if p.field(&first,"\"radius\":",true){x:=p.readRADIUS();v.RADIUS=&x}
 if p.field(&first,"\"local_name\":",true){x:=p.readLocalName();v.LocalName=&x}
 if p.field(&first,"\"eigrp\":",true){x:=p.readEIGRP();v.EIGRP=&x}
 if p.field(&first,"\"ospf\":",true){x:=p.readOSPF();v.OSPF=&x}
 if p.field(&first,"\"igmp\":",true){x:=p.readIGMP();v.IGMP=&x}
 if p.field(&first,"\"slow_protocol\":",true){x:=p.readSlowProtocol();v.SlowProtocol=&x}
 p.need("}");return v
}
