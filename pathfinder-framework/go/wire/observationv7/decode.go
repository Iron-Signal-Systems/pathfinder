package observationv7

import (
 "bytes"
 "encoding/json"
 "errors"
 "fmt"
 protocol "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationprotocol"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
)

const MaxRecordBytes=v6.MaxArchiveRecordBytes
const maxJSONDepth=80
type ResolvedRecord struct{
 Base v6.ResolvedRecord
 Control *protocol.ControlEvidence
 UnknownText uint64
 NoRecordText uint64
}

// Validator owns reusable comparison scratch. Use one per sequential
// validation worker, never concurrently. This is the candidate strict
// reference boundary, not yet the optimized managed receiver hot path.
type Validator struct{scratch []byte}

func DecodeResolved(raw []byte,expectedSensorID string)(ResolvedRecord,error){
 var v Validator
 return v.Decode(raw,expectedSensorID)
}
func(v *Validator) Decode(raw []byte,expectedSensorID string)(ResolvedRecord,error){
 if r,ok:=decodePlainRecord(raw);ok{return resolveCandidate(r,expectedSensorID)}
 return v.decodeReference(raw,expectedSensorID)
}

// The ASCII fast path decodes directly into owned typed fields and
// checks canonical field spelling/order as it reads. No whole-record
// JSON grammar scan or re-encoding for ordinary or plain control records.
func decodePlainRecord(raw []byte)(Record,bool){
 b,n,ok:=v6.DecodePlainBasePrefix(raw);if !ok{return Record{},false}
 r:=Record{Record:b}
 if bytes.HasPrefix(raw[n:],[]byte(",\"control\":")){
  n+=len(",\"control\":")
  c,k,ok:=protocol.DecodePlainControl(raw[n:]);if !ok{return Record{},false}
  r.Control=&c;n+=k
 }
 return r,n+1==len(raw)&&raw[n]=='}'
}

func(v *Validator) decodeReference(raw []byte,expectedSensorID string)(ResolvedRecord,error){
 var r Record
 if len(raw)==0||len(raw)>MaxRecordBytes||!boundedJSONDepth(raw){return ResolvedRecord{},errors.New("v7 invalid record size or depth")}
 // Decode the complete typed structure once; comparison below rejects
 // unknown, missing, duplicate, reordered and null-substituted fields.
 if err:=json.Unmarshal(raw,&r);err!=nil{return ResolvedRecord{},fmt.Errorf("v7 decode: %w",err)}
 canonical,err:=AppendCanonical(v.scratch[:0],r)
 if err!=nil{return ResolvedRecord{},err}
 v.scratch=canonical[:0]
 if !bytes.Equal(raw,canonical){return ResolvedRecord{},errors.New("v7 noncanonical complete record")}
 return resolveCandidate(r,expectedSensorID)
}
func resolveCandidate(r Record,expectedSensorID string)(ResolvedRecord,error){
 if r.SchemaVersion!=Version{return ResolvedRecord{},errors.New("v7 unsupported version")}
 if r.SensorID==""||r.SensorID==v5.ValueNotKnown||r.SensorID==v5.ValueNoRecord||(expectedSensorID!=""&&r.SensorID!=expectedSensorID){return ResolvedRecord{},errors.New("v7 invalid sensor identity")}
 if err:=validateControl(r);err!=nil{return ResolvedRecord{},err}
 base,unknown,noRecord,err:=v6.ResolveOwnedBase(r.Record)
 if err!=nil{return ResolvedRecord{},err}
 return ResolvedRecord{Base:base,Control:r.Control,UnknownText:unknown,NoRecordText:noRecord},nil
}

// DecodeVerifiedResolved uses the standard-library canonical oracle,
// independently of the producer's direct encoder and A's Validator.
// No source record, comparison buffer or decoded object is shared with A.
// The common semantic rules remain intentionally identical.
func DecodeVerifiedResolved(raw []byte,expectedSensorID string)(ResolvedRecord,error){
 var r Record
 if len(raw)==0||len(raw)>MaxRecordBytes||!boundedJSONDepth(raw){return ResolvedRecord{},errors.New("v7 invalid record size or depth")}
 if err:=json.Unmarshal(raw,&r);err!=nil{return ResolvedRecord{},err}
 if r.SchemaVersion!=Version||r.SensorID==""||r.SensorID==v5.ValueNotKnown||r.SensorID==v5.ValueNoRecord||(expectedSensorID!=""&&r.SensorID!=expectedSensorID){return ResolvedRecord{},errors.New("v7 invalid version or identity")}
 canonical,err:=json.Marshal(r);if err!=nil{return ResolvedRecord{},err}
 if !bytes.Equal(raw,canonical){return ResolvedRecord{},errors.New("v7 B noncanonical original")}
 if err=validateControl(r);err!=nil{return ResolvedRecord{},err}
 base,unknown,noRecord,err:=v6.ResolveOwnedBase(r.Record)
 if err!=nil{return ResolvedRecord{},err}
 return ResolvedRecord{Base:base,Control:r.Control,UnknownText:unknown,NoRecordText:noRecord},nil
}

// This cheap preflight bounds nesting before recursively decoding DHCPv6
// relay/options. The JSON decoder still validates the full grammar.
func boundedJSONDepth(raw []byte)bool{
 depth:=0;quoted:=false;escaped:=false
 for _,c:=range raw{
  if quoted{
   if escaped{escaped=false;continue}
   if c=='\\'{escaped=true;continue}
   if c=='"'{quoted=false}
   continue
  }
  switch c{
  case '"':quoted=true
  case '{','[':depth++;if depth>maxJSONDepth{return false}
  case '}',']':depth--;if depth<0{return false}
  }
 }
 return depth==0&&!quoted
}
func stateOK(s protocol.DecodeState)bool{
 switch s{case protocol.Complete,protocol.Truncated,protocol.Malformed,protocol.Unsupported:return true};return false
}
func validateControl(r Record)error{
 c:=r.Control
 if c==nil{return nil}
 if c.FrameState!=""&&(!stateOK(c.FrameState)||c.FrameState==protocol.Complete){return errors.New("v7 invalid or redundant frame state")}
 if len(c.VLANs)>8{return errors.New("v7 VLAN stack exceeds bound")}
 for _,t:=range c.VLANs{if t.TPID!=0x8100&&t.TPID!=0x88a8&&t.TPID!=0x9100{return errors.New("v7 invalid VLAN TPID")}}
 if len(c.VLANs)>0{
  t:=c.VLANs[0].TCI
  if r.Ethernet.VLANID!=int(t&0xfff)||r.Ethernet.VLANPriority!=uint8(t>>13){return errors.New("v7 outer VLAN mismatch")}
 }
 if c.Fragment!=nil{
  if c.Fragment.OffsetUnits>8191{return errors.New("v7 fragment offset out of range")}
  if r.Network==nil{return errors.New("v7 fragment without network header")}
  fragmented:=c.Fragment.More||c.Fragment.OffsetUnits!=0
  if r.Network.Fragmented!=fragmented{return errors.New("v7 fragment state mismatch")}
  if fragmented&&c.FrameState!=protocol.Unsupported&&c.FrameState!=protocol.Truncated{return errors.New("v7 non-atomic fragment without incomplete decode state")}
 }
 family,ipProto:="",""
 if r.Network!=nil{family=r.Network.Family;ipProto=r.Network.Protocol}
 eth,llc:=r.Ethernet.EtherType,r.Ethernet.LLCProtocol
 udp:=func(ports ...uint16)bool{
  if r.UDP==nil{return false}
  for _,p:=range ports{if r.UDP.Source==p||r.UDP.Destination==p{return true}}
  return false
 }
 tcp:=func(p uint16)bool{return r.TCP!=nil&&(r.TCP.Source==p||r.TCP.Destination==p)}
 count:=0
 check:=func(present bool,matched bool,state protocol.DecodeState)error{
  if !present{return nil}
  count++
  if !matched||!stateOK(state){return errors.New("v7 inconsistent control protocol or decode state")}
  return nil
 }
 if x:=c.SpanningTree;x!=nil{if err:=check(true,(llc=="stp"&&x.Encapsulation=="ieee_llc")||(llc=="pvst"&&x.Encapsulation=="cisco_snap"),x.State);err!=nil{return err}}
 if x:=c.CDP;x!=nil{if err:=check(true,llc=="cdp",x.State);err!=nil{return err}}
 if x:=c.LLDP;x!=nil{if err:=check(true,eth=="lldp",x.State);err!=nil{return err}}
 if x:=c.EAPOL;x!=nil{if err:=check(true,eth=="eapol",x.State);err!=nil{return err}}
 if x:=c.SlowProtocol;x!=nil{if err:=check(true,eth=="slow_protocols",x.State);err!=nil{return err}}
 if x:=c.DHCPv4;x!=nil{if err:=check(true,family=="ipv4"&&udp(67,68),x.State);err!=nil{return err}}
 if x:=c.DHCPv6;x!=nil{if err:=check(true,family=="ipv6"&&udp(546,547),x.State);err!=nil{return err}}
 if x:=c.RADIUS;x!=nil{if err:=check(true,udp(1812,1813,1645,1646,3799),x.State);err!=nil{return err}}
 if x:=c.LocalName;x!=nil{if err:=check(true,(x.Protocol=="llmnr"&&(udp(5355)||tcp(5355)))||(x.Protocol=="nbns"&&family=="ipv4"&&udp(137)),x.State);err!=nil{return err}}
 if x:=c.ND;x!=nil{
  if err:=check(true,family=="ipv6"&&ipProto=="icmpv6"&&r.ICMP!=nil&&x.Type>=133&&x.Type<=137&&x.Type==r.ICMP.Type&&(x.Code==nil||*x.Code==r.ICMP.Code),x.State);err!=nil{return err}
 }
 if x:=c.EIGRP;x!=nil{if err:=check(true,ipProto=="eigrp",x.State);err!=nil{return err}}
 if x:=c.OSPF;x!=nil{if err:=check(true,ipProto=="ospf",x.State);err!=nil{return err}}
 if x:=c.IGMP;x!=nil{if err:=check(true,family=="ipv4"&&ipProto=="igmp",x.State);err!=nil{return err}}
 if count>1{return errors.New("v7 conflicting selected protocol blocks")}
 if count==0&&c.FrameState==""&&len(c.VLANs)==0&&c.Fragment==nil{return errors.New("v7 redundant empty control")}
 if count!=0&&c.Fragment!=nil&&(c.Fragment.More||c.Fragment.OffsetUnits!=0){return errors.New("v7 application block on non-atomic fragment")}
 return nil
}
