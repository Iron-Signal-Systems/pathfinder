// Code generated from the typed observationprotocol JSON field roster.
// Do not hand-edit field order independently of the model. The independent
// encoding/json parity test is the schema-change gate.
package observationprotocol
import("encoding/base64";"strconv";"unicode/utf8")

// AppendControlCanonical appends directly to the caller-owned buffer.
// No reflection, maps, intermediate JSON or per-block marshal operation.
func AppendControlCanonical(dst []byte,v ControlEvidence)[]byte{
 e:=controlEncoder{dst:dst};e.appendControlEvidence(v);return e.dst
}
type controlEncoder struct{dst []byte}
func(e *controlEncoder) literal(s string){e.dst=append(e.dst,s...)}
func(e *controlEncoder) field(first *bool,key string){
 if !*first{e.dst=append(e.dst,',')};*first=false;e.literal(key)
}
func(e *controlEncoder) quoted(s string){
 const hex="0123456789abcdef"
 e.dst=append(e.dst,'"')
 start:=0
 for i:=0;i<len(s);{
  c:=s[i]
  if c<utf8.RuneSelf{
   if c>=0x20&&c!='"'&&c!='\\'&&c!='<'&&c!='>'&&c!='&'{i++;continue}
   e.dst=append(e.dst,s[start:i]...)
   switch c{
   case '"','\\':e.dst=append(e.dst,'\\',c)
   case '\b':e.literal("\\b")
   case '\f':e.literal("\\f")
   case '\n':e.literal("\\n")
   case '\r':e.literal("\\r")
   case '\t':e.literal("\\t")
   default:e.dst=append(e.dst,'\\','u','0','0',hex[c>>4],hex[c&15])
   }
   i++;start=i;continue
  }
  r,n:=utf8.DecodeRuneInString(s[i:])
  if r==utf8.RuneError&&n==1{
   e.dst=append(e.dst,s[start:i]...);e.literal("\\ufffd");i++;start=i;continue
  }
  if r=='\u2028'||r=='\u2029'{
   e.dst=append(e.dst,s[start:i]...);e.dst=append(e.dst,'\\','u','2','0','2',hex[r&15]);i+=n;start=i;continue
  }
  i+=n
 }
 e.dst=append(e.dst,s[start:]...);e.dst=append(e.dst,'"')
}

func(e *controlEncoder) appendBridgeID(v BridgeID){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"priority_system_id\":");e.dst=strconv.AppendUint(e.dst,uint64(v.PrioritySystemID),10)
 e.field(&first,"\"mac\":");e.quoted(v.MAC)
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendBPDUHeader(v BPDUHeader){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"protocol_id\":");e.dst=strconv.AppendUint(e.dst,uint64(v.ProtocolID),10)
 e.field(&first,"\"version\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Version),10)
 e.field(&first,"\"type\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Type),10)
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendBPDUConfiguration(v BPDUConfiguration){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"flags\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Flags),10)
 e.field(&first,"\"root\":");e.appendBridgeID(v.Root)
 e.field(&first,"\"root_path_cost\":");e.dst=strconv.AppendUint(e.dst,uint64(v.RootPathCost),10)
 e.field(&first,"\"bridge\":");e.appendBridgeID(v.Bridge)
 e.field(&first,"\"port_id\":");e.dst=strconv.AppendUint(e.dst,uint64(v.PortID),10)
 e.field(&first,"\"message_age_256s\":");e.dst=strconv.AppendUint(e.dst,uint64(v.MessageAge),10)
 e.field(&first,"\"max_age_256s\":");e.dst=strconv.AppendUint(e.dst,uint64(v.MaxAge),10)
 e.field(&first,"\"hello_time_256s\":");e.dst=strconv.AppendUint(e.dst,uint64(v.HelloTime),10)
 e.field(&first,"\"forward_delay_256s\":");e.dst=strconv.AppendUint(e.dst,uint64(v.ForwardDelay),10)
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendSpanningTree(v SpanningTree){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"encapsulation\":");e.quoted(v.Encapsulation)
 e.field(&first,"\"state\":");e.quoted(string(v.State))
 if v.Header!=nil{e.field(&first,"\"header\":");e.appendBPDUHeader(*v.Header)}
 if v.Configuration!=nil{e.field(&first,"\"configuration\":");e.appendBPDUConfiguration(*v.Configuration)}
 if v.Version1Length!=nil{e.field(&first,"\"version1_length\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.Version1Length),10)}
 if v.MSTP!=nil{e.field(&first,"\"mstp\":");e.appendMSTP(*v.MSTP)}
 if v.OriginatingVLAN!=nil{e.field(&first,"\"originating_vlan\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.OriginatingVLAN),10)}
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendMSTP(v MSTP){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"version3_length\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Version3Length),10)
 e.field(&first,"\"format_selector\":");e.dst=strconv.AppendUint(e.dst,uint64(v.FormatSelector),10)
 e.field(&first,"\"configuration_name_hex\":");e.quoted(v.ConfigurationNameHex)
 e.field(&first,"\"revision\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Revision),10)
 e.field(&first,"\"digest_hex\":");e.quoted(v.DigestHex)
 e.field(&first,"\"internal_root_path_cost\":");e.dst=strconv.AppendUint(e.dst,uint64(v.InternalRootPathCost),10)
 e.field(&first,"\"cist_bridge\":");e.appendBridgeID(v.CISTBridge)
 e.field(&first,"\"remaining_hops\":");e.dst=strconv.AppendUint(e.dst,uint64(v.RemainingHops),10)
 e.field(&first,"\"instances\":");if v.Instances==nil{e.literal("null")}else{e.dst=append(e.dst,'[');for i,x:=range v.Instances{if i>0{e.dst=append(e.dst,',')};e.appendMSTPInstance(x)};e.dst=append(e.dst,']')}
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendMSTPInstance(v MSTPInstance){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"flags\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Flags),10)
 e.field(&first,"\"regional_root\":");e.appendBridgeID(v.RegionalRoot)
 e.field(&first,"\"internal_root_path_cost\":");e.dst=strconv.AppendUint(e.dst,uint64(v.InternalRootPathCost),10)
 e.field(&first,"\"bridge_priority\":");e.dst=strconv.AppendUint(e.dst,uint64(v.BridgePriority),10)
 e.field(&first,"\"port_priority\":");e.dst=strconv.AppendUint(e.dst,uint64(v.PortPriority),10)
 e.field(&first,"\"remaining_hops\":");e.dst=strconv.AppendUint(e.dst,uint64(v.RemainingHops),10)
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendCDP(v CDP){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"state\":");e.quoted(string(v.State))
 if v.Header!=nil{e.field(&first,"\"header\":");e.appendCDPHeader(*v.Header)}
 e.field(&first,"\"tlvs\":");if v.TLVs==nil{e.literal("null")}else{e.dst=append(e.dst,'[');for i,x:=range v.TLVs{if i>0{e.dst=append(e.dst,',')};e.appendCDPTLV(x)};e.dst=append(e.dst,']')}
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendCDPHeader(v CDPHeader){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"version\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Version),10)
 e.field(&first,"\"ttl_seconds\":");e.dst=strconv.AppendUint(e.dst,uint64(v.TTLSeconds),10)
 e.field(&first,"\"checksum\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Checksum),10)
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendCDPTLV(v CDPTLV){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"type\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Type),10)
 e.field(&first,"\"length\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Length),10)
 e.field(&first,"\"state\":");e.quoted(string(v.State))
 if v.Text!=nil{e.field(&first,"\"text\":");e.quoted(*v.Text)}
 if v.TextHex!=nil{e.field(&first,"\"text_hex\":");e.quoted(*v.TextHex)}
 if v.Capabilities!=nil{e.field(&first,"\"capabilities\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.Capabilities),10)}
 if v.NativeVLAN!=nil{e.field(&first,"\"native_vlan\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.NativeVLAN),10)}
 if v.Duplex!=nil{e.field(&first,"\"duplex\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.Duplex),10)}
 if v.MTU!=nil{e.field(&first,"\"mtu\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.MTU),10)}
 if v.AddressCount!=nil{e.field(&first,"\"address_count\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.AddressCount),10)}
 if len(v.Addresses)!=0{e.field(&first,"\"addresses\":");if v.Addresses==nil{e.literal("null")}else{e.dst=append(e.dst,'[');for i,x:=range v.Addresses{if i>0{e.dst=append(e.dst,',')};e.appendCDPAddress(x)};e.dst=append(e.dst,']')}}
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendCDPAddress(v CDPAddress){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"protocol_type\":");e.dst=strconv.AppendUint(e.dst,uint64(v.ProtocolType),10)
 e.field(&first,"\"protocol_hex\":");e.quoted(v.ProtocolHex)
 e.field(&first,"\"address_length\":");e.dst=strconv.AppendUint(e.dst,uint64(v.AddressLength),10)
 if v.IP!=nil{e.field(&first,"\"ip\":");e.quoted(*v.IP)}
 e.field(&first,"\"state\":");e.quoted(string(v.State))
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendLLDP(v LLDP){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"state\":");e.quoted(string(v.State))
 e.field(&first,"\"tlvs\":");if v.TLVs==nil{e.literal("null")}else{e.dst=append(e.dst,'[');for i,x:=range v.TLVs{if i>0{e.dst=append(e.dst,',')};e.appendLLDPTLV(x)};e.dst=append(e.dst,']')}
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendLLDPTLV(v LLDPTLV){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"type\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Type),10)
 e.field(&first,"\"length\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Length),10)
 e.field(&first,"\"state\":");e.quoted(string(v.State))
 if v.Identifier!=nil{e.field(&first,"\"identifier\":");e.appendLLDPIdentifier(*v.Identifier)}
 if v.Text!=nil{e.field(&first,"\"text\":");e.quoted(*v.Text)}
 if v.TextHex!=nil{e.field(&first,"\"text_hex\":");e.quoted(*v.TextHex)}
 if v.TTLSeconds!=nil{e.field(&first,"\"ttl_seconds\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.TTLSeconds),10)}
 if v.Capabilities!=nil{e.field(&first,"\"capabilities\":");e.appendLLDPCapabilities(*v.Capabilities)}
 if v.Management!=nil{e.field(&first,"\"management\":");e.appendLLDPManagement(*v.Management)}
 if v.Organization!=nil{e.field(&first,"\"organization\":");e.appendLLDPOrganization(*v.Organization)}
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendLLDPIdentifier(v LLDPIdentifier){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"subtype\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Subtype),10)
 e.field(&first,"\"value_hex\":");e.quoted(v.ValueHex)
 if v.MAC!=nil{e.field(&first,"\"mac\":");e.quoted(*v.MAC)}
 if v.IP!=nil{e.field(&first,"\"ip\":");e.quoted(*v.IP)}
 if v.Text!=nil{e.field(&first,"\"text\":");e.quoted(*v.Text)}
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendLLDPCapabilities(v LLDPCapabilities){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"supported\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Supported),10)
 e.field(&first,"\"enabled\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Enabled),10)
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendLLDPManagement(v LLDPManagement){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"address_family\":");e.dst=strconv.AppendUint(e.dst,uint64(v.AddressFamily),10)
 e.field(&first,"\"address_hex\":");e.quoted(v.AddressHex)
 if v.IP!=nil{e.field(&first,"\"ip\":");e.quoted(*v.IP)}
 e.field(&first,"\"interface_subtype\":");e.dst=strconv.AppendUint(e.dst,uint64(v.InterfaceSubtype),10)
 e.field(&first,"\"interface_number\":");e.dst=strconv.AppendUint(e.dst,uint64(v.InterfaceNumber),10)
 e.field(&first,"\"oid_hex\":");e.quoted(v.OIDHex)
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendLLDPOrganization(v LLDPOrganization){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"oui\":");e.dst=strconv.AppendUint(e.dst,uint64(v.OUI),10)
 e.field(&first,"\"subtype\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Subtype),10)
 if v.PortVLAN!=nil{e.field(&first,"\"port_vlan\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.PortVLAN),10)}
 if v.MEDCapabilities!=nil{e.field(&first,"\"med_capabilities\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.MEDCapabilities),10)}
 if v.MEDDeviceClass!=nil{e.field(&first,"\"med_device_class\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.MEDDeviceClass),10)}
 if v.MEDPolicy!=nil{e.field(&first,"\"med_policy\":");e.appendLLDPMEDPolicy(*v.MEDPolicy)}
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendLLDPMEDPolicy(v LLDPMEDPolicy){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"application\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Application),10)
 e.field(&first,"\"unknown\":");e.dst=strconv.AppendBool(e.dst,v.Unknown)
 e.field(&first,"\"tagged\":");e.dst=strconv.AppendBool(e.dst,v.Tagged)
 e.field(&first,"\"reserved\":");e.dst=strconv.AppendBool(e.dst,v.Reserved)
 e.field(&first,"\"vlan\":");e.dst=strconv.AppendUint(e.dst,uint64(v.VLAN),10)
 e.field(&first,"\"priority\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Priority),10)
 e.field(&first,"\"dscp\":");e.dst=strconv.AppendUint(e.dst,uint64(v.DSCP),10)
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendDHCPv4(v DHCPv4){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"state\":");e.quoted(string(v.State))
 if v.Header!=nil{e.field(&first,"\"header\":");e.appendDHCPv4Header(*v.Header)}
 e.field(&first,"\"options\":");if v.Options==nil{e.literal("null")}else{e.dst=append(e.dst,'[');for i,x:=range v.Options{if i>0{e.dst=append(e.dst,',')};e.appendDHCPv4Option(x)};e.dst=append(e.dst,']')}
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendDHCPv4Header(v DHCPv4Header){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"operation\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Operation),10)
 e.field(&first,"\"hardware_type\":");e.dst=strconv.AppendUint(e.dst,uint64(v.HardwareType),10)
 e.field(&first,"\"hardware_length\":");e.dst=strconv.AppendUint(e.dst,uint64(v.HardwareLength),10)
 e.field(&first,"\"hops\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Hops),10)
 e.field(&first,"\"transaction_id\":");e.dst=strconv.AppendUint(e.dst,uint64(v.TransactionID),10)
 e.field(&first,"\"seconds\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Seconds),10)
 e.field(&first,"\"flags\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Flags),10)
 e.field(&first,"\"client_ip\":");e.quoted(v.ClientIP)
 e.field(&first,"\"your_ip\":");e.quoted(v.YourIP)
 e.field(&first,"\"server_ip\":");e.quoted(v.ServerIP)
 e.field(&first,"\"relay_ip\":");e.quoted(v.RelayIP)
 e.field(&first,"\"hardware_address_hex\":");e.quoted(v.HardwareAddressHex)
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendDHCPv4Option(v DHCPv4Option){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"area\":");e.quoted(v.Area)
 e.field(&first,"\"code\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Code),10)
 e.field(&first,"\"length\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Length),10)
 e.field(&first,"\"state\":");e.quoted(string(v.State))
 if v.Number!=nil{e.field(&first,"\"number\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.Number),10)}
 if len(v.Addresses)!=0{e.field(&first,"\"addresses\":");if v.Addresses==nil{e.literal("null")}else{e.dst=append(e.dst,'[');for i,x:=range v.Addresses{if i>0{e.dst=append(e.dst,',')};e.quoted(x)};e.dst=append(e.dst,']')}}
 if v.Text!=nil{e.field(&first,"\"text\":");e.quoted(*v.Text)}
 if v.TextHex!=nil{e.field(&first,"\"text_hex\":");e.quoted(*v.TextHex)}
 if v.IdentifierHex!=nil{e.field(&first,"\"identifier_hex\":");e.quoted(*v.IdentifierHex)}
 if len(v.RequestedOptions)!=0{e.field(&first,"\"requested_options\":");if v.RequestedOptions==nil{e.literal("null")}else{e.dst=append(e.dst,'"');e.dst=base64.StdEncoding.AppendEncode(e.dst,v.RequestedOptions);e.dst=append(e.dst,'"')}}
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendDHCPv6(v DHCPv6){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"state\":");e.quoted(string(v.State))
 if v.MessageType!=nil{e.field(&first,"\"message_type\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.MessageType),10)}
 if v.TransactionID!=nil{e.field(&first,"\"transaction_id\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.TransactionID),10)}
 if v.Relay!=nil{e.field(&first,"\"relay\":");e.appendDHCPv6Relay(*v.Relay)}
 e.field(&first,"\"options\":");if v.Options==nil{e.literal("null")}else{e.dst=append(e.dst,'[');for i,x:=range v.Options{if i>0{e.dst=append(e.dst,',')};e.appendDHCPv6Option(x)};e.dst=append(e.dst,']')}
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendDHCPv6Relay(v DHCPv6Relay){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"hop_count\":");e.dst=strconv.AppendUint(e.dst,uint64(v.HopCount),10)
 e.field(&first,"\"link_address\":");e.quoted(v.LinkAddress)
 e.field(&first,"\"peer_address\":");e.quoted(v.PeerAddress)
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendDHCPv6Option(v DHCPv6Option){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"code\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Code),10)
 e.field(&first,"\"length\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Length),10)
 e.field(&first,"\"state\":");e.quoted(string(v.State))
 if v.IdentifierHex!=nil{e.field(&first,"\"identifier_hex\":");e.quoted(*v.IdentifierHex)}
 if v.IAID!=nil{e.field(&first,"\"iaid\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.IAID),10)}
 if v.T1!=nil{e.field(&first,"\"t1\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.T1),10)}
 if v.T2!=nil{e.field(&first,"\"t2\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.T2),10)}
 if v.PreferredLifetime!=nil{e.field(&first,"\"preferred_lifetime\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.PreferredLifetime),10)}
 if v.ValidLifetime!=nil{e.field(&first,"\"valid_lifetime\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.ValidLifetime),10)}
 if v.PrefixLength!=nil{e.field(&first,"\"prefix_length\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.PrefixLength),10)}
 if len(v.Addresses)!=0{e.field(&first,"\"addresses\":");if v.Addresses==nil{e.literal("null")}else{e.dst=append(e.dst,'[');for i,x:=range v.Addresses{if i>0{e.dst=append(e.dst,',')};e.quoted(x)};e.dst=append(e.dst,']')}}
 if v.StatusCode!=nil{e.field(&first,"\"status_code\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.StatusCode),10)}
 if len(v.RequestedOptions)!=0{e.field(&first,"\"requested_options\":");if v.RequestedOptions==nil{e.literal("null")}else{e.dst=append(e.dst,'[');for i,x:=range v.RequestedOptions{if i>0{e.dst=append(e.dst,',')};e.dst=strconv.AppendUint(e.dst,uint64(x),10)};e.dst=append(e.dst,']')}}
 if len(v.Children)!=0{e.field(&first,"\"children\":");if v.Children==nil{e.literal("null")}else{e.dst=append(e.dst,'[');for i,x:=range v.Children{if i>0{e.dst=append(e.dst,',')};e.appendDHCPv6Option(x)};e.dst=append(e.dst,']')}}
 if v.RelayMessage!=nil{e.field(&first,"\"relay_message\":");e.appendDHCPv6(*v.RelayMessage)}
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendNeighborDiscovery(v NeighborDiscovery){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"state\":");e.quoted(string(v.State))
 e.field(&first,"\"type\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Type),10)
 if v.Code!=nil{e.field(&first,"\"code\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.Code),10)}
 if v.Checksum!=nil{e.field(&first,"\"checksum\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.Checksum),10)}
 if v.Reserved!=nil{e.field(&first,"\"reserved\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.Reserved),10)}
 if v.Target!=nil{e.field(&first,"\"target\":");e.quoted(*v.Target)}
 if v.Destination!=nil{e.field(&first,"\"destination\":");e.quoted(*v.Destination)}
 if v.Router!=nil{e.field(&first,"\"router\":");e.appendNDRouterAdvertisement(*v.Router)}
 if v.AdvertisementFlags!=nil{e.field(&first,"\"advertisement_flags\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.AdvertisementFlags),10)}
 e.field(&first,"\"options\":");if v.Options==nil{e.literal("null")}else{e.dst=append(e.dst,'[');for i,x:=range v.Options{if i>0{e.dst=append(e.dst,',')};e.appendNDOption(x)};e.dst=append(e.dst,']')}
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendNDRouterAdvertisement(v NDRouterAdvertisement){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"current_hop_limit\":");e.dst=strconv.AppendUint(e.dst,uint64(v.CurrentHopLimit),10)
 e.field(&first,"\"flags\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Flags),10)
 e.field(&first,"\"router_lifetime_seconds\":");e.dst=strconv.AppendUint(e.dst,uint64(v.RouterLifetimeSeconds),10)
 e.field(&first,"\"reachable_time_ms\":");e.dst=strconv.AppendUint(e.dst,uint64(v.ReachableTimeMS),10)
 e.field(&first,"\"retrans_timer_ms\":");e.dst=strconv.AppendUint(e.dst,uint64(v.RetransTimerMS),10)
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendNDOption(v NDOption){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"type\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Type),10)
 e.field(&first,"\"length_units\":");e.dst=strconv.AppendUint(e.dst,uint64(v.LengthUnits),10)
 e.field(&first,"\"state\":");e.quoted(string(v.State))
 if v.LinkAddressHex!=nil{e.field(&first,"\"link_address_hex\":");e.quoted(*v.LinkAddressHex)}
 if v.Prefix!=nil{e.field(&first,"\"prefix\":");e.quoted(*v.Prefix)}
 if v.PrefixLength!=nil{e.field(&first,"\"prefix_length\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.PrefixLength),10)}
 if v.Flags!=nil{e.field(&first,"\"flags\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.Flags),10)}
 if v.ValidLifetime!=nil{e.field(&first,"\"valid_lifetime\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.ValidLifetime),10)}
 if v.PreferredLifetime!=nil{e.field(&first,"\"preferred_lifetime\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.PreferredLifetime),10)}
 if v.Lifetime!=nil{e.field(&first,"\"lifetime\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.Lifetime),10)}
 if v.MTU!=nil{e.field(&first,"\"mtu\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.MTU),10)}
 if len(v.Addresses)!=0{e.field(&first,"\"addresses\":");if v.Addresses==nil{e.literal("null")}else{e.dst=append(e.dst,'[');for i,x:=range v.Addresses{if i>0{e.dst=append(e.dst,',')};e.quoted(x)};e.dst=append(e.dst,']')}}
 if len(v.Names)!=0{e.field(&first,"\"names\":");if v.Names==nil{e.literal("null")}else{e.dst=append(e.dst,'[');for i,x:=range v.Names{if i>0{e.dst=append(e.dst,',')};e.quoted(x)};e.dst=append(e.dst,']')}}
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendEAPOL(v EAPOL){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"state\":");e.quoted(string(v.State))
 if v.Version!=nil{e.field(&first,"\"version\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.Version),10)}
 if v.PacketType!=nil{e.field(&first,"\"packet_type\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.PacketType),10)}
 if v.BodyLength!=nil{e.field(&first,"\"body_length\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.BodyLength),10)}
 if v.EAP!=nil{e.field(&first,"\"eap\":");e.appendEAPHeader(*v.EAP)}
 if v.KeyDescriptorType!=nil{e.field(&first,"\"key_descriptor_type\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.KeyDescriptorType),10)}
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendEAPHeader(v EAPHeader){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"code\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Code),10)
 e.field(&first,"\"identifier\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Identifier),10)
 e.field(&first,"\"length\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Length),10)
 if v.Method!=nil{e.field(&first,"\"method\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.Method),10)}
 if v.ExpandedVendorID!=nil{e.field(&first,"\"expanded_vendor_id\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.ExpandedVendorID),10)}
 if v.ExpandedVendorType!=nil{e.field(&first,"\"expanded_vendor_type\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.ExpandedVendorType),10)}
 if v.IdentityLength!=nil{e.field(&first,"\"identity_length\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.IdentityLength),10)}
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendRADIUS(v RADIUS){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"state\":");e.quoted(string(v.State))
 if v.Header!=nil{e.field(&first,"\"header\":");e.appendRADIUSHeader(*v.Header)}
 e.field(&first,"\"attributes\":");if v.Attributes==nil{e.literal("null")}else{e.dst=append(e.dst,'[');for i,x:=range v.Attributes{if i>0{e.dst=append(e.dst,',')};e.appendRADIUSAttribute(x)};e.dst=append(e.dst,']')}
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendRADIUSHeader(v RADIUSHeader){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"code\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Code),10)
 e.field(&first,"\"identifier\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Identifier),10)
 e.field(&first,"\"length\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Length),10)
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendRADIUSAttribute(v RADIUSAttribute){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"type\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Type),10)
 e.field(&first,"\"length\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Length),10)
 e.field(&first,"\"state\":");e.quoted(string(v.State))
 if v.Text!=nil{e.field(&first,"\"text\":");e.quoted(*v.Text)}
 if v.TextHex!=nil{e.field(&first,"\"text_hex\":");e.quoted(*v.TextHex)}
 if v.Number!=nil{e.field(&first,"\"number\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.Number),10)}
 if v.Address!=nil{e.field(&first,"\"address\":");e.quoted(*v.Address)}
 if v.VendorID!=nil{e.field(&first,"\"vendor_id\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.VendorID),10)}
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendEIGRP(v EIGRP){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"state\":");e.quoted(string(v.State))
 if v.Header!=nil{e.field(&first,"\"header\":");e.appendEIGRPHeader(*v.Header)}
 e.field(&first,"\"tlvs\":");if v.TLVs==nil{e.literal("null")}else{e.dst=append(e.dst,'[');for i,x:=range v.TLVs{if i>0{e.dst=append(e.dst,',')};e.appendEIGRPTLV(x)};e.dst=append(e.dst,']')}
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendEIGRPHeader(v EIGRPHeader){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"version\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Version),10)
 e.field(&first,"\"opcode\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Opcode),10)
 e.field(&first,"\"checksum\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Checksum),10)
 e.field(&first,"\"flags\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Flags),10)
 e.field(&first,"\"sequence\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Sequence),10)
 e.field(&first,"\"acknowledgment\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Acknowledgment),10)
 e.field(&first,"\"virtual_router_id\":");e.dst=strconv.AppendUint(e.dst,uint64(v.VirtualRouterID),10)
 e.field(&first,"\"autonomous_system\":");e.dst=strconv.AppendUint(e.dst,uint64(v.AutonomousSystem),10)
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendEIGRPTLV(v EIGRPTLV){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"type\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Type),10)
 e.field(&first,"\"length\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Length),10)
 e.field(&first,"\"state\":");e.quoted(string(v.State))
 if len(v.MetricCoefficients)!=0{e.field(&first,"\"metric_coefficients\":");if v.MetricCoefficients==nil{e.literal("null")}else{e.dst=append(e.dst,'"');e.dst=base64.StdEncoding.AppendEncode(e.dst,v.MetricCoefficients);e.dst=append(e.dst,'"')}}
 if v.HoldSeconds!=nil{e.field(&first,"\"hold_seconds\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.HoldSeconds),10)}
 if len(v.SoftwareVersion)!=0{e.field(&first,"\"software_version\":");if v.SoftwareVersion==nil{e.literal("null")}else{e.dst=append(e.dst,'"');e.dst=base64.StdEncoding.AppendEncode(e.dst,v.SoftwareVersion);e.dst=append(e.dst,'"')}}
 if v.MulticastSequence!=nil{e.field(&first,"\"multicast_sequence\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.MulticastSequence),10)}
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendOSPF(v OSPF){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"state\":");e.quoted(string(v.State))
 if v.Header!=nil{e.field(&first,"\"header\":");e.appendOSPFHeader(*v.Header)}
 if v.Hello!=nil{e.field(&first,"\"hello\":");e.appendOSPFHello(*v.Hello)}
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendOSPFHeader(v OSPFHeader){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"version\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Version),10)
 e.field(&first,"\"type\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Type),10)
 e.field(&first,"\"length\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Length),10)
 e.field(&first,"\"router_id\":");e.quoted(v.RouterID)
 e.field(&first,"\"area_id\":");e.quoted(v.AreaID)
 e.field(&first,"\"checksum\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Checksum),10)
 if v.AuthenticationType!=nil{e.field(&first,"\"authentication_type\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.AuthenticationType),10)}
 if v.InstanceID!=nil{e.field(&first,"\"instance_id\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.InstanceID),10)}
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendOSPFHello(v OSPFHello){
 e.dst=append(e.dst,'{');first:=true
 if v.NetworkMask!=nil{e.field(&first,"\"network_mask\":");e.quoted(*v.NetworkMask)}
 if v.InterfaceID!=nil{e.field(&first,"\"interface_id\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.InterfaceID),10)}
 e.field(&first,"\"hello_interval\":");e.dst=strconv.AppendUint(e.dst,uint64(v.HelloInterval),10)
 e.field(&first,"\"dead_interval\":");e.dst=strconv.AppendUint(e.dst,uint64(v.DeadInterval),10)
 e.field(&first,"\"options\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Options),10)
 e.field(&first,"\"priority\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Priority),10)
 e.field(&first,"\"designated_router\":");e.quoted(v.DesignatedRouter)
 e.field(&first,"\"backup_designated_router\":");e.quoted(v.BackupDesignatedRouter)
 e.field(&first,"\"neighbors\":");if v.Neighbors==nil{e.literal("null")}else{e.dst=append(e.dst,'[');for i,x:=range v.Neighbors{if i>0{e.dst=append(e.dst,',')};e.quoted(x)};e.dst=append(e.dst,']')}
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendIGMP(v IGMP){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"state\":");e.quoted(string(v.State))
 if v.Type!=nil{e.field(&first,"\"type\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.Type),10)}
 if v.Code!=nil{e.field(&first,"\"code\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.Code),10)}
 if v.Checksum!=nil{e.field(&first,"\"checksum\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.Checksum),10)}
 if v.Group!=nil{e.field(&first,"\"group\":");e.quoted(*v.Group)}
 if v.QueryFlags!=nil{e.field(&first,"\"query_flags\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.QueryFlags),10)}
 if v.QueryIntervalCode!=nil{e.field(&first,"\"query_interval_code\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.QueryIntervalCode),10)}
 if len(v.Sources)!=0{e.field(&first,"\"sources\":");if v.Sources==nil{e.literal("null")}else{e.dst=append(e.dst,'[');for i,x:=range v.Sources{if i>0{e.dst=append(e.dst,',')};e.quoted(x)};e.dst=append(e.dst,']')}}
 if len(v.Groups)!=0{e.field(&first,"\"groups\":");if v.Groups==nil{e.literal("null")}else{e.dst=append(e.dst,'[');for i,x:=range v.Groups{if i>0{e.dst=append(e.dst,',')};e.appendIGMPGroup(x)};e.dst=append(e.dst,']')}}
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendIGMPGroup(v IGMPGroup){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"type\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Type),10)
 e.field(&first,"\"address\":");e.quoted(v.Address)
 e.field(&first,"\"auxiliary_words\":");e.dst=strconv.AppendUint(e.dst,uint64(v.AuxiliaryWords),10)
 e.field(&first,"\"sources\":");if v.Sources==nil{e.literal("null")}else{e.dst=append(e.dst,'[');for i,x:=range v.Sources{if i>0{e.dst=append(e.dst,',')};e.quoted(x)};e.dst=append(e.dst,']')}
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendSlowProtocol(v SlowProtocol){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"state\":");e.quoted(string(v.State))
 if v.Subtype!=nil{e.field(&first,"\"subtype\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.Subtype),10)}
 if v.Version!=nil{e.field(&first,"\"version\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.Version),10)}
 if len(v.TLVs)!=0{e.field(&first,"\"tlvs\":");if v.TLVs==nil{e.literal("null")}else{e.dst=append(e.dst,'[');for i,x:=range v.TLVs{if i>0{e.dst=append(e.dst,',')};e.appendLACPTLV(x)};e.dst=append(e.dst,']')}}
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendLACPTLV(v LACPTLV){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"type\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Type),10)
 e.field(&first,"\"length\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Length),10)
 e.field(&first,"\"state\":");e.quoted(string(v.State))
 if v.Participant!=nil{e.field(&first,"\"participant\":");e.appendLACPParticipant(*v.Participant)}
 if v.CollectorMaxDelay!=nil{e.field(&first,"\"collector_max_delay\":");e.dst=strconv.AppendUint(e.dst,uint64(*v.CollectorMaxDelay),10)}
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendLACPParticipant(v LACPParticipant){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"system_priority\":");e.dst=strconv.AppendUint(e.dst,uint64(v.SystemPriority),10)
 e.field(&first,"\"system_mac\":");e.quoted(v.SystemMAC)
 e.field(&first,"\"key\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Key),10)
 e.field(&first,"\"port_priority\":");e.dst=strconv.AppendUint(e.dst,uint64(v.PortPriority),10)
 e.field(&first,"\"port\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Port),10)
 e.field(&first,"\"state\":");e.dst=strconv.AppendUint(e.dst,uint64(v.State),10)
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendLocalName(v LocalName){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"protocol\":");e.quoted(v.Protocol)
 e.field(&first,"\"state\":");e.quoted(string(v.State))
 if v.Header!=nil{e.field(&first,"\"header\":");e.appendLocalNameHeader(*v.Header)}
 if len(v.Questions)!=0{e.field(&first,"\"questions\":");if v.Questions==nil{e.literal("null")}else{e.dst=append(e.dst,'[');for i,x:=range v.Questions{if i>0{e.dst=append(e.dst,',')};e.appendLocalNameQuestion(x)};e.dst=append(e.dst,']')}}
 if len(v.Records)!=0{e.field(&first,"\"records\":");if v.Records==nil{e.literal("null")}else{e.dst=append(e.dst,'[');for i,x:=range v.Records{if i>0{e.dst=append(e.dst,',')};e.appendLocalNameRecord(x)};e.dst=append(e.dst,']')}}
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendLocalNameHeader(v LocalNameHeader){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"id\":");e.dst=strconv.AppendUint(e.dst,uint64(v.ID),10)
 e.field(&first,"\"flags\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Flags),10)
 e.field(&first,"\"question_count\":");e.dst=strconv.AppendUint(e.dst,uint64(v.QuestionCount),10)
 e.field(&first,"\"answer_count\":");e.dst=strconv.AppendUint(e.dst,uint64(v.AnswerCount),10)
 e.field(&first,"\"authority_count\":");e.dst=strconv.AppendUint(e.dst,uint64(v.AuthorityCount),10)
 e.field(&first,"\"additional_count\":");e.dst=strconv.AppendUint(e.dst,uint64(v.AdditionalCount),10)
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendLocalNameQuestion(v LocalNameQuestion){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"name\":");e.quoted(v.Name)
 e.field(&first,"\"type\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Type),10)
 e.field(&first,"\"class\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Class),10)
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendLocalNameRecord(v LocalNameRecord){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"section\":");e.quoted(v.Section)
 e.field(&first,"\"name\":");e.quoted(v.Name)
 e.field(&first,"\"type\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Type),10)
 e.field(&first,"\"class\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Class),10)
 e.field(&first,"\"ttl\":");e.dst=strconv.AppendUint(e.dst,uint64(v.TTL),10)
 e.field(&first,"\"length\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Length),10)
 e.field(&first,"\"state\":");e.quoted(string(v.State))
 if len(v.Addresses)!=0{e.field(&first,"\"addresses\":");if v.Addresses==nil{e.literal("null")}else{e.dst=append(e.dst,'[');for i,x:=range v.Addresses{if i>0{e.dst=append(e.dst,',')};e.quoted(x)};e.dst=append(e.dst,']')}}
 if v.Target!=nil{e.field(&first,"\"target\":");e.quoted(*v.Target)}
 if len(v.NBAddresses)!=0{e.field(&first,"\"nb_addresses\":");if v.NBAddresses==nil{e.literal("null")}else{e.dst=append(e.dst,'[');for i,x:=range v.NBAddresses{if i>0{e.dst=append(e.dst,',')};e.appendNBAddress(x)};e.dst=append(e.dst,']')}}
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendNBAddress(v NBAddress){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"flags\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Flags),10)
 e.field(&first,"\"ip\":");e.quoted(v.IP)
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendVLANTag(v VLANTag){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"tpid\":");e.dst=strconv.AppendUint(e.dst,uint64(v.TPID),10)
 e.field(&first,"\"tci\":");e.dst=strconv.AppendUint(e.dst,uint64(v.TCI),10)
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendIPFragment(v IPFragment){
 e.dst=append(e.dst,'{');first:=true
 e.field(&first,"\"offset_units\":");e.dst=strconv.AppendUint(e.dst,uint64(v.OffsetUnits),10)
 e.field(&first,"\"more\":");e.dst=strconv.AppendBool(e.dst,v.More)
 e.field(&first,"\"identification\":");e.dst=strconv.AppendUint(e.dst,uint64(v.Identification),10)
 e.dst=append(e.dst,'}')
}
func(e *controlEncoder) appendControlEvidence(v ControlEvidence){
 e.dst=append(e.dst,'{');first:=true
 if v.FrameState!=""{e.field(&first,"\"frame_state\":");e.quoted(string(v.FrameState))}
 if len(v.VLANs)!=0{e.field(&first,"\"vlans\":");if v.VLANs==nil{e.literal("null")}else{e.dst=append(e.dst,'[');for i,x:=range v.VLANs{if i>0{e.dst=append(e.dst,',')};e.appendVLANTag(x)};e.dst=append(e.dst,']')}}
 if v.Fragment!=nil{e.field(&first,"\"fragment\":");e.appendIPFragment(*v.Fragment)}
 if v.SpanningTree!=nil{e.field(&first,"\"spanning_tree\":");e.appendSpanningTree(*v.SpanningTree)}
 if v.CDP!=nil{e.field(&first,"\"cdp\":");e.appendCDP(*v.CDP)}
 if v.LLDP!=nil{e.field(&first,"\"lldp\":");e.appendLLDP(*v.LLDP)}
 if v.DHCPv4!=nil{e.field(&first,"\"dhcpv4\":");e.appendDHCPv4(*v.DHCPv4)}
 if v.DHCPv6!=nil{e.field(&first,"\"dhcpv6\":");e.appendDHCPv6(*v.DHCPv6)}
 if v.ND!=nil{e.field(&first,"\"nd\":");e.appendNeighborDiscovery(*v.ND)}
 if v.EAPOL!=nil{e.field(&first,"\"eapol\":");e.appendEAPOL(*v.EAPOL)}
 if v.RADIUS!=nil{e.field(&first,"\"radius\":");e.appendRADIUS(*v.RADIUS)}
 if v.LocalName!=nil{e.field(&first,"\"local_name\":");e.appendLocalName(*v.LocalName)}
 if v.EIGRP!=nil{e.field(&first,"\"eigrp\":");e.appendEIGRP(*v.EIGRP)}
 if v.OSPF!=nil{e.field(&first,"\"ospf\":");e.appendOSPF(*v.OSPF)}
 if v.IGMP!=nil{e.field(&first,"\"igmp\":");e.appendIGMP(*v.IGMP)}
 if v.SlowProtocol!=nil{e.field(&first,"\"slow_protocol\":");e.appendSlowProtocol(*v.SlowProtocol)}
 e.dst=append(e.dst,'}')
}
