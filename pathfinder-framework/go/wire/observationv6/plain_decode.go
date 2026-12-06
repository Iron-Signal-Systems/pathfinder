package observationv6

import (
 "bytes"
 "strconv"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
)

// plainDecoder recognizes the compact canonical ASCII subset emitted by
// ordinary native capture. It decodes fields directly, with no reflection,
// generic JSON scan or re-encoding. Any unsupported spelling goes through
// the existing strict decoder; this parser never normalizes evidence.
type plainDecoder struct { raw []byte; pos int; bad bool }
func(p *plainDecoder) take(s string)bool{
 if p.bad||!bytes.HasPrefix(p.raw[p.pos:],[]byte(s)){return false}
 p.pos+=len(s);return true
}
func(p *plainDecoder) need(s string){if !p.take(s){p.bad=true}}
func(p *plainDecoder) str()string{
 if !p.take("\""){p.bad=true;return ""}
 start:=p.pos
 for p.pos<len(p.raw){
  c:=p.raw[p.pos]
  if c=='"'{v:=string(p.raw[start:p.pos]);p.pos++;return v}
  // Escapes, HTML-sensitive chars and non-ASCII go to the strict oracle.
  if c<0x20||c>=0x80||c=='\\'||c=='<'||c=='>'||c=='&'{p.bad=true;return ""}
  p.pos++
 }
 p.bad=true;return ""
}
func(p *plainDecoder) digits(signed bool)[]byte{
 if p.bad{return nil}
 start:=p.pos
 negative:=signed&&p.take("-")
 if p.pos>=len(p.raw)||p.raw[p.pos]<'0'||p.raw[p.pos]>'9'{p.bad=true;return nil}
 if p.raw[p.pos]=='0'{
  p.pos++
  if negative||(p.pos<len(p.raw)&&p.raw[p.pos]>='0'&&p.raw[p.pos]<='9'){p.bad=true}
 }else{
  for p.pos<len(p.raw)&&p.raw[p.pos]>='0'&&p.raw[p.pos]<='9'{p.pos++}
 }
 return p.raw[start:p.pos]
}
func(p *plainDecoder) signed(bits int)int64{
 d:=p.digits(true);if p.bad{return 0}
 v,e:=strconv.ParseInt(string(d),10,bits);if e!=nil{p.bad=true};return v
}
func(p *plainDecoder) unsigned(bits int)uint64{
 d:=p.digits(false);if p.bad{return 0}
 v,e:=strconv.ParseUint(string(d),10,bits);if e!=nil{p.bad=true};return v
}
func(p *plainDecoder) boolean()bool{
 if p.take("true"){return true};if p.take("false"){return false};p.bad=true;return false
}
func readPlainSlice[T any](p *plainDecoder,read func()T)[]T{
 if p.take("null"){return nil}
 p.need("[")
 if p.bad{return nil}
 out:=[]T{}
 if p.take("]"){return out}
 for !p.bad{
  v:=read();if p.bad{return nil};out=append(out,v)
  if p.take("]"){return out}
  p.need(",")
 }
 return nil
}
func decodePlainWire(raw []byte)(Record,bool){
 p:=plainDecoder{raw:raw};r:=p.readRecord()
 return r,!p.bad&&p.pos==len(raw)
}

func(p *plainDecoder) readRecord() Record{
 v:=p.readRecordPrefix()
 p.need("}")
 return v
}

// DecodePlainBasePrefix recognizes canonical ASCII base fields without
// consuming the outer closing brace. Version, identity, semantic checks
// and any trailing extensions remain the caller's responsibility.
// The returned record owns its decoded strings and collections.
func DecodePlainBasePrefix(raw []byte)(Record,int,bool){
 if len(raw)==0||len(raw)>MaxArchiveRecordBytes{return Record{},0,false}
 p:=plainDecoder{raw:raw};r:=p.readRecordPrefix()
 return r,p.pos,!p.bad
}
func(p *plainDecoder) readRecordPrefix() Record{
 var v Record
 p.need("{")
 p.need("\"schema_version\":");v.SchemaVersion=p.str()
 p.need(",\"kind\":");v.Kind=p.str()
 p.need(",\"sensor_id\":");v.SensorID=p.str()
 p.need(",\"timestamp_ns\":");v.TimestampNS=p.signed(64)
 p.need(",\"timestamp_source\":");v.TimestampSource=p.str()
 p.need(",\"interface\":");v.Interface=p.str()
 p.need(",\"interface_index\":");v.InterfaceIndex=int(p.signed(strconv.IntSize))
 p.need(",\"captured_length\":");v.CapturedLength=uint32(p.unsigned(32))
 p.need(",\"context\":");v.Context=p.readContext()
 p.need(",\"ethernet\":");v.Ethernet=p.readEthernet()
 if p.take(",\"ip\":"){x:=p.readNetwork();v.Network=&x}
 if p.take(",\"tcp\":"){x:=p.readTCP();v.TCP=&x}
 if p.take(",\"udp\":"){x:=p.readPorts();v.UDP=&x}
 if p.take(",\"icmp\":"){x:=p.readICMP();v.ICMP=&x}
 if p.take(",\"transport_residual\":"){x:=p.readTransport();v.Residual=&x}
 if p.take(",\"arp\":"){x:=p.readARP();v.ARP=&x}
 if p.take(",\"dns\":"){x:=p.readDNS();v.DNS=&x}
 if p.take(",\"tls\":"){x:=p.readTLS();v.TLS=&x}
 if p.take(",\"enrichment\":"){p.bad=true}
 if p.take(",\"unknown_text\":"){v.UnknownText=uint64(p.unsigned(64));if v.UnknownText==0{p.bad=true}}
 if p.take(",\"no_record_text\":"){v.NoRecordText=uint64(p.unsigned(64));if v.NoRecordText==0{p.bad=true}}
 return v
}

func(p *plainDecoder) readTCP() TCP{
 var v TCP
 p.need("{")
 p.need("\"src_port\":");v.Source=uint16(p.unsigned(16))
 p.need(",\"dst_port\":");v.Destination=uint16(p.unsigned(16))
 p.need(",\"flags\":");v.Flags=readPlainSlice(p,func() string{return p.str()})
 p.need("}");return v
}

func(p *plainDecoder) readPorts() Ports{
 var v Ports
 p.need("{")
 p.need("\"src_port\":");v.Source=uint16(p.unsigned(16))
 p.need(",\"dst_port\":");v.Destination=uint16(p.unsigned(16))
 p.need("}");return v
}

func(p *plainDecoder) readICMP() ICMP{
 var v ICMP
 p.need("{")
 p.need("\"type\":");v.Type=uint8(p.unsigned(8))
 p.need(",\"code\":");v.Code=uint8(p.unsigned(8))
 p.need("}");return v
}

func(p *plainDecoder) readContext() v5.Context{
 var v v5.Context
 p.need("{")
 p.need("\"direction\":");v.Direction=p.str()
 p.need(",\"kernel_offload_suspected\":");v.KernelOffloadSuspected=p.boolean()
 p.need(",\"network_name\":");v.NetworkName=p.str()
 p.need(",\"svi\":");v.SVI=p.str()
 p.need(",\"vlan_id\":");v.VLANID=int(p.signed(strconv.IntSize))
 p.need(",\"zone\":");v.Zone=p.str()
 p.need("}");return v
}

func(p *plainDecoder) readEthernet() v5.Ethernet{
 var v v5.Ethernet
 p.need("{")
 p.need("\"destination_mac\":");v.DestinationMAC=p.str()
 p.need(",\"ethertype\":");v.EtherType=p.str()
 p.need(",\"frame_format\":");v.FrameFormat=p.str()
 p.need(",\"ieee_802_3_length\":");v.IEEE8023Length=uint16(p.unsigned(16))
 p.need(",\"llc_protocol\":");v.LLCProtocol=p.str()
 p.need(",\"source_mac\":");v.SourceMAC=p.str()
 p.need(",\"vlan_id\":");v.VLANID=int(p.signed(strconv.IntSize))
 p.need(",\"vlan_priority\":");v.VLANPriority=uint8(p.unsigned(8))
 p.need("}");return v
}

func(p *plainDecoder) readNetwork() v5.Network{
 var v v5.Network
 p.need("{")
 p.need("\"destination_ip\":");v.DestinationIP=p.str()
 p.need(",\"dscp\":");v.DSCP=uint8(p.unsigned(8))
 p.need(",\"ecn\":");v.ECN=uint8(p.unsigned(8))
 p.need(",\"family\":");v.Family=p.str()
 p.need(",\"fragmented\":");v.Fragmented=p.boolean()
 p.need(",\"hop_limit\":");v.HopLimit=uint8(p.unsigned(8))
 p.need(",\"length\":");v.Length=uint32(p.unsigned(32))
 p.need(",\"protocol\":");v.Protocol=p.str()
 p.need(",\"source_ip\":");v.SourceIP=p.str()
 p.need("}");return v
}

func(p *plainDecoder) readTransport() v5.Transport{
 var v v5.Transport
 p.need("{")
 p.need("\"destination_port\":");v.DestinationPort=uint16(p.unsigned(16))
 p.need(",\"icmp_code\":");v.ICMPCode=uint8(p.unsigned(8))
 p.need(",\"icmp_type\":");v.ICMPType=uint8(p.unsigned(8))
 p.need(",\"source_port\":");v.SourcePort=uint16(p.unsigned(16))
 p.need(",\"tcp_flags\":");v.TCPFlags=readPlainSlice(p,func() string{return p.str()})
 p.need("}");return v
}

func(p *plainDecoder) readARP() v5.ARP{
 var v v5.ARP
 p.need("{")
 p.need("\"operation\":");v.Operation=p.str()
 p.need(",\"sender_ip\":");v.SenderIP=p.str()
 p.need(",\"sender_mac\":");v.SenderMAC=p.str()
 p.need(",\"target_ip\":");v.TargetIP=p.str()
 p.need(",\"target_mac\":");v.TargetMAC=p.str()
 p.need("}");return v
}

func(p *plainDecoder) readDNS() v5.DNS{
 var v v5.DNS
 p.need("{")
 p.need("\"additionals\":");v.Additionals=readPlainSlice(p,func() v5.DNSRecord{return p.readDNSRecord()})
 p.need(",\"answers\":");v.Answers=readPlainSlice(p,func() v5.DNSRecord{return p.readDNSRecord()})
 p.need(",\"authoritative\":");v.Authoritative=p.boolean()
 p.need(",\"authorities\":");v.Authorities=readPlainSlice(p,func() v5.DNSRecord{return p.readDNSRecord()})
 p.need(",\"edns\":");v.EDNS=p.readDNSEDNS()
 p.need(",\"message_type\":");v.MessageType=p.str()
 p.need(",\"query_name\":");v.QueryName=p.str()
 p.need(",\"query_type\":");v.QueryType=p.str()
 p.need(",\"questions\":");v.Questions=readPlainSlice(p,func() v5.DNSQuestion{return p.readDNSQuestion()})
 p.need(",\"recursion_available\":");v.RecursionAvailable=p.boolean()
 p.need(",\"recursion_desired\":");v.RecursionDesired=p.boolean()
 p.need(",\"response_addresses\":");v.ResponseAddresses=readPlainSlice(p,func() string{return p.str()})
 p.need(",\"response_code\":");v.ResponseCode=p.str()
 p.need(",\"response_names\":");v.ResponseNames=readPlainSlice(p,func() string{return p.str()})
 p.need(",\"transaction_id\":");v.TransactionID=p.str()
 p.need(",\"truncated\":");v.Truncated=p.boolean()
 p.need("}");return v
}

func(p *plainDecoder) readDNSEDNS() v5.DNSEDNS{
 var v v5.DNSEDNS
 p.need("{")
 p.need("\"dnssec_ok\":");v.DNSSECOK=p.boolean()
 p.need(",\"extended_rcode\":");v.ExtendedRCode=uint8(p.unsigned(8))
 p.need(",\"option_count\":");v.OptionCount=uint16(p.unsigned(16))
 p.need(",\"present\":");v.Present=p.boolean()
 p.need(",\"udp_size\":");v.UDPSize=uint16(p.unsigned(16))
 p.need(",\"version\":");v.Version=uint8(p.unsigned(8))
 p.need("}");return v
}

func(p *plainDecoder) readDNSQuestion() v5.DNSQuestion{
 var v v5.DNSQuestion
 p.need("{")
 p.need("\"name\":");v.Name=p.str()
 p.need(",\"type\":");v.Type=p.str()
 p.need("}");return v
}

func(p *plainDecoder) readDNSRecord() v5.DNSRecord{
 var v v5.DNSRecord
 p.need("{")
 p.need("\"class\":");v.Class=p.str()
 p.need(",\"name\":");v.Name=p.str()
 p.need(",\"ttl\":");v.TTL=uint32(p.unsigned(32))
 p.need(",\"type\":");v.Type=p.str()
 p.need(",\"value\":");v.Value=p.str()
 p.need("}");return v
}

func(p *plainDecoder) readTLS() v5.TLS{
 var v v5.TLS
 p.need("{")
 p.need("\"client_hello_observed\":");v.ClientHelloObserved=p.boolean()
 p.need(",\"sni\":");v.SNI=p.str()
 p.need("}");return v
}
