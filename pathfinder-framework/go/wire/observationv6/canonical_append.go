package observationv6

import (
 "encoding/json"
 "strconv"
 "time"
 "unicode/utf8"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
)

// AppendCanonical appends the exact encoding/json canonical V6 representation.
// No reflection or per-field intermediate JSON for the ordinary packet path.
// dst remains caller-owned; on error its original length is restored.
func AppendCanonical(dst []byte, r Record) ([]byte,error) {
 e:=canonicalEncoder{dst:dst}
 e.record(r)
 if e.err!=nil{return dst,e.err}
 return e.dst,nil
}

// AppendEncode preserves the existing V5 conversion contract while allowing a
// synchronous caller to reuse its output buffer. Native capture follows separately.
func AppendEncode(dst []byte,o v5.Observation)([]byte,error){
 r,err:=FromV5(o);if err!=nil{return dst,err}
 return AppendCanonical(dst,r)
}
type canonicalEncoder struct{ dst []byte;err error }
func(e *canonicalEncoder) literal(s string){e.dst=append(e.dst,s...)}
func(e *canonicalEncoder) signed(v int64){e.dst=strconv.AppendInt(e.dst,v,10)}
func(e *canonicalEncoder) unsigned(v uint64){e.dst=strconv.AppendUint(e.dst,v,10)}
func(e *canonicalEncoder) boolean(v bool){e.dst=strconv.AppendBool(e.dst,v)}
func(e *canonicalEncoder) timestamp(v time.Time){
 if e.err!=nil{return}
 // Use the standard time encoding for uncommon enrichment records, including
 // exact RFC3339Nano behavior and invalid-year/offset errors.
 b,err:=json.Marshal(v);if err!=nil{e.err=err;return};e.dst=append(e.dst,b...)
}
func(e *canonicalEncoder) quoted(s string){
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

func(e *canonicalEncoder) record(v Record){
 e.literal("{")
 e.literal("\"schema_version\":");e.quoted(v.SchemaVersion)
 e.literal(",\"kind\":");e.quoted(v.Kind)
 e.literal(",\"sensor_id\":");e.quoted(v.SensorID)
 e.literal(",\"timestamp_ns\":");e.signed(int64(v.TimestampNS))
 e.literal(",\"timestamp_source\":");e.quoted(v.TimestampSource)
 e.literal(",\"interface\":");e.quoted(v.Interface)
 e.literal(",\"interface_index\":");e.signed(int64(v.InterfaceIndex))
 e.literal(",\"captured_length\":");e.unsigned(uint64(v.CapturedLength))
 e.literal(",\"context\":");e.context(v.Context)
 e.literal(",\"ethernet\":");e.ethernet(v.Ethernet)
 if v.Network!=nil{e.literal(",\"ip\":");e.network(*v.Network)}
 if v.TCP!=nil{e.literal(",\"tcp\":");e.tCP(*v.TCP)}
 if v.UDP!=nil{e.literal(",\"udp\":");e.ports(*v.UDP)}
 if v.ICMP!=nil{e.literal(",\"icmp\":");e.iCMP(*v.ICMP)}
 if v.Residual!=nil{e.literal(",\"transport_residual\":");e.transport(*v.Residual)}
 if v.ARP!=nil{e.literal(",\"arp\":");e.aRP(*v.ARP)}
 if v.DNS!=nil{e.literal(",\"dns\":");e.dNS(*v.DNS)}
 if v.TLS!=nil{e.literal(",\"tls\":");e.tLS(*v.TLS)}
 if v.Enrichment!=nil{e.literal(",\"enrichment\":");e.enrichment(*v.Enrichment)}
 if v.UnknownText!=0{e.literal(",\"unknown_text\":");e.unsigned(uint64(v.UnknownText))}
 if v.NoRecordText!=0{e.literal(",\"no_record_text\":");e.unsigned(uint64(v.NoRecordText))}
 e.literal("}")
}

func(e *canonicalEncoder) tCP(v TCP){
 e.literal("{")
 e.literal("\"src_port\":");e.unsigned(uint64(v.Source))
 e.literal(",\"dst_port\":");e.unsigned(uint64(v.Destination))
 e.literal(",\"flags\":");if v.Flags==nil{e.literal("null")}else{e.literal("[");for i,x:=range v.Flags{if i>0{e.literal(",")};e.quoted(x)};e.literal("]")}
 e.literal("}")
}

func(e *canonicalEncoder) ports(v Ports){
 e.literal("{")
 e.literal("\"src_port\":");e.unsigned(uint64(v.Source))
 e.literal(",\"dst_port\":");e.unsigned(uint64(v.Destination))
 e.literal("}")
}

func(e *canonicalEncoder) iCMP(v ICMP){
 e.literal("{")
 e.literal("\"type\":");e.unsigned(uint64(v.Type))
 e.literal(",\"code\":");e.unsigned(uint64(v.Code))
 e.literal("}")
}

func(e *canonicalEncoder) context(v v5.Context){
 e.literal("{")
 e.literal("\"direction\":");e.quoted(v.Direction)
 e.literal(",\"kernel_offload_suspected\":");e.boolean(v.KernelOffloadSuspected)
 e.literal(",\"network_name\":");e.quoted(v.NetworkName)
 e.literal(",\"svi\":");e.quoted(v.SVI)
 e.literal(",\"vlan_id\":");e.signed(int64(v.VLANID))
 e.literal(",\"zone\":");e.quoted(v.Zone)
 e.literal("}")
}

func(e *canonicalEncoder) ethernet(v v5.Ethernet){
 e.literal("{")
 e.literal("\"destination_mac\":");e.quoted(v.DestinationMAC)
 e.literal(",\"ethertype\":");e.quoted(v.EtherType)
 e.literal(",\"frame_format\":");e.quoted(v.FrameFormat)
 e.literal(",\"ieee_802_3_length\":");e.unsigned(uint64(v.IEEE8023Length))
 e.literal(",\"llc_protocol\":");e.quoted(v.LLCProtocol)
 e.literal(",\"source_mac\":");e.quoted(v.SourceMAC)
 e.literal(",\"vlan_id\":");e.signed(int64(v.VLANID))
 e.literal(",\"vlan_priority\":");e.unsigned(uint64(v.VLANPriority))
 e.literal("}")
}

func(e *canonicalEncoder) network(v v5.Network){
 e.literal("{")
 e.literal("\"destination_ip\":");e.quoted(v.DestinationIP)
 e.literal(",\"dscp\":");e.unsigned(uint64(v.DSCP))
 e.literal(",\"ecn\":");e.unsigned(uint64(v.ECN))
 e.literal(",\"family\":");e.quoted(v.Family)
 e.literal(",\"fragmented\":");e.boolean(v.Fragmented)
 e.literal(",\"hop_limit\":");e.unsigned(uint64(v.HopLimit))
 e.literal(",\"length\":");e.unsigned(uint64(v.Length))
 e.literal(",\"protocol\":");e.quoted(v.Protocol)
 e.literal(",\"source_ip\":");e.quoted(v.SourceIP)
 e.literal("}")
}

func(e *canonicalEncoder) transport(v v5.Transport){
 e.literal("{")
 e.literal("\"destination_port\":");e.unsigned(uint64(v.DestinationPort))
 e.literal(",\"icmp_code\":");e.unsigned(uint64(v.ICMPCode))
 e.literal(",\"icmp_type\":");e.unsigned(uint64(v.ICMPType))
 e.literal(",\"source_port\":");e.unsigned(uint64(v.SourcePort))
 e.literal(",\"tcp_flags\":");if v.TCPFlags==nil{e.literal("null")}else{e.literal("[");for i,x:=range v.TCPFlags{if i>0{e.literal(",")};e.quoted(x)};e.literal("]")}
 e.literal("}")
}

func(e *canonicalEncoder) aRP(v v5.ARP){
 e.literal("{")
 e.literal("\"operation\":");e.quoted(v.Operation)
 e.literal(",\"sender_ip\":");e.quoted(v.SenderIP)
 e.literal(",\"sender_mac\":");e.quoted(v.SenderMAC)
 e.literal(",\"target_ip\":");e.quoted(v.TargetIP)
 e.literal(",\"target_mac\":");e.quoted(v.TargetMAC)
 e.literal("}")
}

func(e *canonicalEncoder) dNS(v v5.DNS){
 e.literal("{")
 e.literal("\"additionals\":");if v.Additionals==nil{e.literal("null")}else{e.literal("[");for i,x:=range v.Additionals{if i>0{e.literal(",")};e.dNSRecord(x)};e.literal("]")}
 e.literal(",\"answers\":");if v.Answers==nil{e.literal("null")}else{e.literal("[");for i,x:=range v.Answers{if i>0{e.literal(",")};e.dNSRecord(x)};e.literal("]")}
 e.literal(",\"authoritative\":");e.boolean(v.Authoritative)
 e.literal(",\"authorities\":");if v.Authorities==nil{e.literal("null")}else{e.literal("[");for i,x:=range v.Authorities{if i>0{e.literal(",")};e.dNSRecord(x)};e.literal("]")}
 e.literal(",\"edns\":");e.dNSEDNS(v.EDNS)
 e.literal(",\"message_type\":");e.quoted(v.MessageType)
 e.literal(",\"query_name\":");e.quoted(v.QueryName)
 e.literal(",\"query_type\":");e.quoted(v.QueryType)
 e.literal(",\"questions\":");if v.Questions==nil{e.literal("null")}else{e.literal("[");for i,x:=range v.Questions{if i>0{e.literal(",")};e.dNSQuestion(x)};e.literal("]")}
 e.literal(",\"recursion_available\":");e.boolean(v.RecursionAvailable)
 e.literal(",\"recursion_desired\":");e.boolean(v.RecursionDesired)
 e.literal(",\"response_addresses\":");if v.ResponseAddresses==nil{e.literal("null")}else{e.literal("[");for i,x:=range v.ResponseAddresses{if i>0{e.literal(",")};e.quoted(x)};e.literal("]")}
 e.literal(",\"response_code\":");e.quoted(v.ResponseCode)
 e.literal(",\"response_names\":");if v.ResponseNames==nil{e.literal("null")}else{e.literal("[");for i,x:=range v.ResponseNames{if i>0{e.literal(",")};e.quoted(x)};e.literal("]")}
 e.literal(",\"transaction_id\":");e.quoted(v.TransactionID)
 e.literal(",\"truncated\":");e.boolean(v.Truncated)
 e.literal("}")
}

func(e *canonicalEncoder) dNSEDNS(v v5.DNSEDNS){
 e.literal("{")
 e.literal("\"dnssec_ok\":");e.boolean(v.DNSSECOK)
 e.literal(",\"extended_rcode\":");e.unsigned(uint64(v.ExtendedRCode))
 e.literal(",\"option_count\":");e.unsigned(uint64(v.OptionCount))
 e.literal(",\"present\":");e.boolean(v.Present)
 e.literal(",\"udp_size\":");e.unsigned(uint64(v.UDPSize))
 e.literal(",\"version\":");e.unsigned(uint64(v.Version))
 e.literal("}")
}

func(e *canonicalEncoder) dNSQuestion(v v5.DNSQuestion){
 e.literal("{")
 e.literal("\"name\":");e.quoted(v.Name)
 e.literal(",\"type\":");e.quoted(v.Type)
 e.literal("}")
}

func(e *canonicalEncoder) dNSRecord(v v5.DNSRecord){
 e.literal("{")
 e.literal("\"class\":");e.quoted(v.Class)
 e.literal(",\"name\":");e.quoted(v.Name)
 e.literal(",\"ttl\":");e.unsigned(uint64(v.TTL))
 e.literal(",\"type\":");e.quoted(v.Type)
 e.literal(",\"value\":");e.quoted(v.Value)
 e.literal("}")
}

func(e *canonicalEncoder) tLS(v v5.TLS){
 e.literal("{")
 e.literal("\"client_hello_observed\":");e.boolean(v.ClientHelloObserved)
 e.literal(",\"sni\":");e.quoted(v.SNI)
 e.literal("}")
}

func(e *canonicalEncoder) enrichment(v v5.Enrichment){
 e.literal("{")
 e.literal("\"destination_names\":");if v.DestinationNames==nil{e.literal("null")}else{e.literal("[");for i,x:=range v.DestinationNames{if i>0{e.literal(",")};e.nameRecord(x)};e.literal("]")}
 e.literal(",\"source_names\":");if v.SourceNames==nil{e.literal("null")}else{e.literal("[");for i,x:=range v.SourceNames{if i>0{e.literal(",")};e.nameRecord(x)};e.literal("]")}
 e.literal("}")
}

func(e *canonicalEncoder) nameRecord(v v5.NameRecord){
 e.literal("{")
 e.literal("\"observed_at\":");e.timestamp(v.ObservedAt)
 e.literal(",\"source\":");e.quoted(v.Source)
 e.literal(",\"value\":");e.quoted(v.Value)
 e.literal("}")
}
