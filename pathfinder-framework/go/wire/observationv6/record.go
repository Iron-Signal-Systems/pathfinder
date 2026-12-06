// Package observationv6 defines an experimental protocol-specific evidence
// encoding. Experimental capture output is supported; backend admission is not.
package observationv6

import (
 "fmt"
 "reflect"
 "time"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
)
const Version="6"
type Ports struct {
 Source uint16 `json:"src_port"`
 Destination uint16 `json:"dst_port"`
}
type TCP struct {
 Ports
 Flags []string `json:"flags"`
}
type ICMP struct {
 Type uint8 `json:"type"`
 Code uint8 `json:"code"`
}
// Kind identifies base protocol, not an exclusive application protocol.
// DNS and TLS are independent extensions to underlying transport evidence.
type Record struct {
 SchemaVersion string `json:"schema_version"`
 Kind string `json:"kind"`
 SensorID string `json:"sensor_id"`
 TimestampNS int64 `json:"timestamp_ns"`
 TimestampSource string `json:"timestamp_source"`
 Interface string `json:"interface"`
 InterfaceIndex int `json:"interface_index"`
 CapturedLength uint32 `json:"captured_length"`
 Context v5.Context `json:"context"`
 Ethernet v5.Ethernet `json:"ethernet"`
 Network *v5.Network `json:"ip,omitempty"`
 TCP *TCP `json:"tcp,omitempty"`
 UDP *Ports `json:"udp,omitempty"`
 ICMP *ICMP `json:"icmp,omitempty"`
 // Preserve unusual transport facts instead of dropping them.
 Residual *v5.Transport `json:"transport_residual,omitempty"`
 ARP *v5.ARP `json:"arp,omitempty"`
 DNS *v5.DNS `json:"dns,omitempty"`
 TLS *v5.TLS `json:"tls,omitempty"`
 Enrichment *v5.Enrichment `json:"enrichment,omitempty"`
 // Fixed bit assignments distinguish literal empty strings from V5
 // unknown and no-record sentinels represented by empty strings.
 UnknownText uint64 `json:"unknown_text,omitempty"`
 NoRecordText uint64 `json:"no_record_text,omitempty"`
}
func kind(o v5.Observed)string{
 if o.ARP.Operation!=v5.ValueNoRecord||o.Ethernet.EtherType=="arp"{return "arp"}
 switch o.Network.Protocol{
 case "tcp":return "tcp"
 case "udp":return "udp"
 case "icmp","icmpv6","ipv6-icmp":return "icmp"
 }
 if o.Network.Family=="ipv4"||o.Network.Family=="ipv6"{return "other_ip"}
 return "other_l2"
}
// Comparisons in the hot encoder must preserve nil versus initialized
// empty slices. Use explicit typed checks instead of reflection.
func presentComparable[T comparable](value,empty T)*T{
 if value==empty{return nil}
 return &value
}
func defaultSlice[T any](v []T)bool{return v!=nil&&len(v)==0}
func presentDNS(v v5.DNS,d v5.DNS)*v5.DNS{
 if defaultSlice(v.Additionals)&&defaultSlice(v.Answers)&&defaultSlice(v.Authorities)&&
 defaultSlice(v.Questions)&&defaultSlice(v.ResponseAddresses)&&defaultSlice(v.ResponseNames)&&
 v.Authoritative==d.Authoritative&&v.EDNS==d.EDNS&&v.MessageType==d.MessageType&&
 v.QueryName==d.QueryName&&v.QueryType==d.QueryType&&v.RecursionAvailable==d.RecursionAvailable&&
 v.RecursionDesired==d.RecursionDesired&&v.ResponseCode==d.ResponseCode&&v.TransactionID==d.TransactionID&&v.Truncated==d.Truncated{return nil}
 return &v
}
func presentEnrichment(v v5.Enrichment)*v5.Enrichment{
 if defaultSlice(v.SourceNames)&&defaultSlice(v.DestinationNames){return nil}
 return &v
}
func presentTransport(v v5.Transport)*v5.Transport{
 if v.SourcePort==0&&v.DestinationPort==0&&v.ICMPCode==0&&v.ICMPType==0&&defaultSlice(v.TCPFlags){return nil}
 return &v
}
var defaults=v5.New()

// Positions remain fixed even if an optional structure is absent. Nested
// DNS resource records and enrichment strings are unchanged in this slice.
func(r *Record) textFields()[27]*string{
 a:=[27]*string{&r.SensorID,&r.TimestampSource,&r.Interface,
 &r.Context.Direction,&r.Context.NetworkName,&r.Context.SVI,&r.Context.Zone,
 &r.Ethernet.DestinationMAC,&r.Ethernet.EtherType,&r.Ethernet.FrameFormat,
 &r.Ethernet.LLCProtocol,&r.Ethernet.SourceMAC}
 if r.Network!=nil{a[12]=&r.Network.DestinationIP;a[13]=&r.Network.Family;a[14]=&r.Network.Protocol;a[15]=&r.Network.SourceIP}
 if r.ARP!=nil{a[16]=&r.ARP.Operation;a[17]=&r.ARP.SenderIP;a[18]=&r.ARP.SenderMAC;a[19]=&r.ARP.TargetIP;a[20]=&r.ARP.TargetMAC}
 if r.DNS!=nil{a[21]=&r.DNS.MessageType;a[22]=&r.DNS.QueryName;a[23]=&r.DNS.QueryType;a[24]=&r.DNS.ResponseCode;a[25]=&r.DNS.TransactionID}
 if r.TLS!=nil{a[26]=&r.TLS.SNI}
 return a
}
func(r *Record) packText(){
 for i,p:=range r.textFields(){
  if p==nil{continue}
  switch *p{
  case v5.ValueNotKnown:r.UnknownText|=1<<i;*p=""
  case v5.ValueNoRecord:r.NoRecordText|=1<<i;*p=""
  }
 }
}
func(r *Record) unpackText()error{
 fields:=r.textFields()
 if r.UnknownText&r.NoRecordText!=0||(r.UnknownText|r.NoRecordText)>>len(fields)!=0{return fmt.Errorf("v6 invalid text state mask")}
 for i,p:=range fields{
  u,n:=r.UnknownText&(1<<i)!=0,r.NoRecordText&(1<<i)!=0
  if !u&&!n{continue}
  if p==nil||*p!=""{return fmt.Errorf("v6 text state on absent or nonempty field %d",i)}
  if u{*p=v5.ValueNotKnown}else{*p=v5.ValueNoRecord}
 }
 return nil
}
// FromV5 preserves all typed V5 facts, including derived DNS fields,
// empty/nil collections and unusual transport combinations.
func FromV5(o v5.Observation)(Record,error){
 if o.SchemaVersion!=v5.SchemaVersion||o.ObservedAt.IsZero(){return Record{},fmt.Errorf("v6 invalid source version or time")}
 ns:=o.ObservedAt.UnixNano()
 if !time.Unix(0,ns).Equal(o.ObservedAt){return Record{},fmt.Errorf("v6 timestamp outside int64 nanosecond range")}
 d:=defaults
 x:=o.Observed
 r:=Record{SchemaVersion:Version,Kind:kind(x),SensorID:o.SensorID,TimestampNS:ns,
 TimestampSource:o.TimestampSource,Interface:x.Interface,InterfaceIndex:x.InterfaceIndex,
 CapturedLength:x.CapturedLength,Context:o.Context,Ethernet:x.Ethernet,
 Network:presentComparable(x.Network,d.Observed.Network),ARP:presentComparable(x.ARP,d.Observed.ARP),
 DNS:presentDNS(x.DNS,d.Observed.DNS),TLS:presentComparable(x.TLS,d.Observed.TLS),
 Enrichment:presentEnrichment(o.Enrichment)}
 t:=x.Transport
 residual:=t
 switch r.Kind{
 case "tcp":
  r.TCP=&TCP{Ports:Ports{t.SourcePort,t.DestinationPort},Flags:t.TCPFlags}
  residual.SourcePort=0;residual.DestinationPort=0;residual.TCPFlags=d.Observed.Transport.TCPFlags
 case "udp":
  r.UDP=&Ports{t.SourcePort,t.DestinationPort};residual.SourcePort=0;residual.DestinationPort=0
 case "icmp":
  r.ICMP=&ICMP{Type:t.ICMPType,Code:t.ICMPCode};residual.ICMPType=0;residual.ICMPCode=0
 }
 r.Residual=presentTransport(residual)
 r.packText()
 return r,nil
}
// ToV5 is an offline equivalence oracle, not a backend fast path.
func ToV5(input Record)(v5.Observation,error){
 r:=input
 if r.Network!=nil{x:=*r.Network;r.Network=&x}
 if r.ARP!=nil{x:=*r.ARP;r.ARP=&x}
 if r.DNS!=nil{x:=*r.DNS;r.DNS=&x}
 if r.TLS!=nil{x:=*r.TLS;r.TLS=&x}
 if r.SchemaVersion!=Version{return v5.Observation{},fmt.Errorf("v6 unsupported schema")}
 if err:=r.unpackText();err!=nil{return v5.Observation{},err}
 o:=v5.New()
 o.SensorID=r.SensorID;o.ObservedAt=time.Unix(0,r.TimestampNS).UTC();o.TimestampSource=r.TimestampSource
 o.Context=r.Context;o.Observed.Ethernet=r.Ethernet;o.Observed.Interface=r.Interface
 o.Observed.InterfaceIndex=r.InterfaceIndex;o.Observed.CapturedLength=r.CapturedLength
 if r.Network!=nil{o.Observed.Network=*r.Network}
 if r.ARP!=nil{o.Observed.ARP=*r.ARP}
 if r.DNS!=nil{o.Observed.DNS=*r.DNS}
 if r.TLS!=nil{o.Observed.TLS=*r.TLS}
 if r.Enrichment!=nil{o.Enrichment=*r.Enrichment}
 if r.Residual!=nil{o.Observed.Transport=*r.Residual}
 if r.TCP!=nil{o.Observed.Transport.SourcePort=r.TCP.Source;o.Observed.Transport.DestinationPort=r.TCP.Destination;o.Observed.Transport.TCPFlags=r.TCP.Flags}
 if r.UDP!=nil{o.Observed.Transport.SourcePort=r.UDP.Source;o.Observed.Transport.DestinationPort=r.UDP.Destination}
 if r.ICMP!=nil{o.Observed.Transport.ICMPType=r.ICMP.Type;o.Observed.Transport.ICMPCode=r.ICMP.Code}
 canonical,err:=FromV5(o)
 if err!=nil{return v5.Observation{},err}
 if !reflect.DeepEqual(canonical,input){return v5.Observation{},fmt.Errorf("v6 noncanonical protocol or field representation")}
 return o,nil
}
func Encode(o v5.Observation)([]byte,error){
 return AppendEncode(nil,o)
}

// AppendNative encodes an exclusively owned, unmasked native capture record.
// Optional blocks and Kind have already been selected by the frame decoder.
// The text masks are derived once; no V5 observation is constructed.
func AppendNative(dst []byte,r *Record,at time.Time)([]byte,error){
 if err:=PrepareNative(r,at);err!=nil{return dst,err}
 return AppendCanonical(dst,*r)
}

// PrepareNative packs the existing base fields exactly once. The caller
// must exclusively own all pointer fields. This does not admit a new wire
// version or write any bytes.
func PrepareNative(r *Record,at time.Time)error{
 if r==nil||r.SchemaVersion!=Version||at.IsZero()||r.UnknownText!=0||r.NoRecordText!=0{return fmt.Errorf("invalid native V6 capture record")}
 ns:=at.UnixNano()
 if !time.Unix(0,ns).Equal(at){return fmt.Errorf("v6 timestamp outside int64 nanosecond range")}
 r.TimestampNS=ns
 r.packText()
 return nil
}
