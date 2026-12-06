package observationv6

import(
 "fmt"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
)

// ResolvedRecord is an in-memory projection view, NOT a wire record.
// Optional blocks remain absent; text sentinels are restored and masks
// cleared. Do not serialize this view as V6 evidence.
type ResolvedRecord Record

// DecodeResolved validates complete wire JSON and native semantic rules.
// It does not construct a V5 observation, re-encode V5 or use reflection.
// The offline roundtrip decoder remains the independent equivalence oracle.
// The compact canonical path decodes directly; unusual representations
// retain strict standard-library wire comparison.
func DecodeResolved(raw []byte,expectedSensorID string)(ResolvedRecord,error){
 r,_,_,err:=DecodeResolvedWithTextState(raw,expectedSensorID)
 return r,err
}
// DecodeResolvedWithTextState also returns the source sentinel masks.
func DecodeResolvedWithTextState(raw []byte,expectedSensorID string)(ResolvedRecord,uint64,uint64,error){
 return decodeResolved(raw,expectedSensorID,false)
}
// DecodeVerifiedResolvedWithTextState uses B's independent strict JSON
// decoder, not A's compact parser, then validates the native V6 semantics.
// The V5 roundtrip is an offline equivalence oracle, never SQL hot-path work.
func DecodeVerifiedResolvedWithTextState(raw []byte,expectedSensorID string)(ResolvedRecord,uint64,uint64,error){
 return decodeResolved(raw,expectedSensorID,true)
}
func decodeResolved(raw []byte,expectedSensorID string,independent bool)(ResolvedRecord,uint64,uint64,error){
 decode:=decodeNativeWire
 if independent{decode=decodeWire}
 r,err:=decode(raw,expectedSensorID);if err!=nil{return ResolvedRecord{},0,0,err}
 return ResolveOwnedBase(r)
}

// ResolveOwnedBase validates and restores an already decoded, exclusively
// owned base record. The version must have been checked at the wire
// boundary; this helper neither decodes JSON nor admits another schema.
// Nested pointers are mutated to restore original text states.
func ResolveOwnedBase(r Record)(ResolvedRecord,uint64,uint64,error){
 unknown,noRecord:=r.UnknownText,r.NoRecordText
 // The decoded record owns its fields. Restore text in place, but first
 // reject literal sentinel spellings where the encoder requires masks.
 for _,p:=range r.textFields(){
  if p!=nil&&(*p==v5.ValueNotKnown||*p==v5.ValueNoRecord){return ResolvedRecord{},0,0,fmt.Errorf("v6 unpacked sentinel on wire")}
 }
 if err:=r.unpackText();err!=nil{return ResolvedRecord{},0,0,err}
 r.UnknownText=0;r.NoRecordText=0
 if err:=validateResolved(r);err!=nil{return ResolvedRecord{},0,0,err}
 return ResolvedRecord(r),unknown,noRecord,nil
}
func validateResolved(r Record)error{
 d:=defaults.Observed
 if r.Network!=nil&&*r.Network==d.Network||
 r.ARP!=nil&&*r.ARP==d.ARP||
 r.TLS!=nil&&*r.TLS==d.TLS||
 r.DNS!=nil&&presentDNS(*r.DNS,d.DNS)==nil||
 r.Enrichment!=nil&&presentEnrichment(*r.Enrichment)==nil||
 r.Residual!=nil&&presentTransport(*r.Residual)==nil{return fmt.Errorf("v6 redundant default block")}
 // Match the encoder's classification priority, including unusual ARP
 // and transport combinations and absent optional IP evidence.
 arpOp,proto,family:=d.ARP.Operation,d.Network.Protocol,d.Network.Family
 if r.ARP!=nil{arpOp=r.ARP.Operation}
 if r.Network!=nil{proto=r.Network.Protocol;family=r.Network.Family}
 kind:="other_l2"
 switch{
 case arpOp!=v5.ValueNoRecord||r.Ethernet.EtherType=="arp":kind="arp"
 case proto=="tcp":kind="tcp"
 case proto=="udp":kind="udp"
 case proto=="icmp"||proto=="icmpv6"||proto=="ipv6-icmp":kind="icmp"
 case family=="ipv4"||family=="ipv6":kind="other_ip"
 }
 if r.Kind!=kind||(r.TCP!=nil)!=(kind=="tcp")||(r.UDP!=nil)!=(kind=="udp")||(r.ICMP!=nil)!=(kind=="icmp"){
  return fmt.Errorf("v6 inconsistent protocol blocks")
 }
 // Transport values represented by a typed primary block must not be
 // duplicated in residual evidence, including nil vs initialized flags.
 if t:=r.Residual;t!=nil{
  switch kind{
  case "tcp":
   if t.SourcePort!=0||t.DestinationPort!=0||!defaultSlice(t.TCPFlags){return fmt.Errorf("v6 duplicated TCP residual")}
  case "udp":
   if t.SourcePort!=0||t.DestinationPort!=0{return fmt.Errorf("v6 duplicated UDP residual")}
  case "icmp":
   if t.ICMPType!=0||t.ICMPCode!=0{return fmt.Errorf("v6 duplicated ICMP residual")}
  }
 }
 return nil
}
