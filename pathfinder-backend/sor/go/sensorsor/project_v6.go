package sensorsor

import(
 "encoding/json"
 "fmt"
 "time"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
)

// AppendV6Native projects canonical V6 directly. Explicit development
// entry point: live receiver and C1 admission remain closed until the
// complete versioned backend and verifier are tested. Retain original
// compact source JSON in raw_record, never synthesize a V5 parent.
func(e *Evidence) AppendV6Native(ctx Context,segmentOrdinal int64,raw []byte,expectedSensor string)error{
 return e.appendV6Native(ctx,segmentOrdinal,raw,expectedSensor,false)
}
// AppendVerifiedV6Native independently validates the canonical V5 oracle
// and projects the same decoded source, without a second JSON parse.
func(e *Evidence) AppendVerifiedV6Native(ctx Context,segmentOrdinal int64,raw []byte,expectedSensor string)error{
 return e.appendV6Native(ctx,segmentOrdinal,raw,expectedSensor,true)
}
// Native relational NULL is typed nil; literal text is never a COPY escape.
func(e *Evidence) v6OptionalText(s string)any{
 if !e.relational{return null(s)}
 switch s{case "","not_known","no_record":return nil}
 return s
}
func(e *Evidence) appendV6Native(ctx Context,segmentOrdinal int64,raw []byte,expectedSensor string,oracle bool)error{
 if !e.IsNative(){return fmt.Errorf("V6 requires native evidence")}
 order:=ctx.StartOrdinal+e.Count
 if order<1||segmentOrdinal<1{return fmt.Errorf("invalid source ordinals")}
 decode:=v6.DecodeResolvedWithTextState
 if oracle{decode=v6.DecodeVerifiedResolvedWithTextState}
 r,unknown,noRecord,err:=decode(raw,expectedSensor);if err!=nil{return err}
 return e.appendResolvedObservation(ctx,segmentOrdinal,raw,r,unknown,noRecord)
}

func(e *Evidence) appendResolvedObservation(ctx Context,segmentOrdinal int64,raw []byte,r v6.ResolvedRecord,unknown,noRecord uint64)error{
 order:=ctx.StartOrdinal+e.Count
 if order<1||segmentOrdinal<1{return fmt.Errorf("invalid source ordinals")}
 at:=time.Unix(0,r.TimestampNS).UTC()
 id:=sourceRecordID(ctx.BatchUUID,order)
 var n v5.Network
 if r.Network!=nil{n=*r.Network}
 sip,err:=e.projectIP(n.SourceIP);if err!=nil{return err}
 dip,err:=e.projectIP(n.DestinationIP);if err!=nil{return err}
 sm,err:=e.projectMAC(r.Ethernet.SourceMAC);if err!=nil{return err}
 dm,err:=e.projectMAC(r.Ethernet.DestinationMAC);if err!=nil{return err}
 var sport,dport int
 if r.Residual!=nil{sport=int(r.Residual.SourcePort);dport=int(r.Residual.DestinationPort)}
 if r.TCP!=nil{sport=int(r.TCP.Source);dport=int(r.TCP.Destination)}
 if r.UDP!=nil{sport=int(r.UDP.Source);dport=int(r.UDP.Destination)}
 var dns v5.DNS
 if r.DNS!=nil{dns=*r.DNS}
 var tls v5.TLS
 if r.TLS!=nil{tls=*r.TLS}
 var arp string
 if r.ARP!=nil{arp=r.ARP.Operation}
 // Prepare every potentially fallible child before appending the parent.
 // Typed DNS records have no extra fields; canonical child JSON is
 // equivalent to the V5 child representation. Parent raw remains V6.
 type child struct{section string;ordinal int;record v5.DNSRecord;raw json.RawMessage}
 var children []child
 for _,section:=range []struct{name string;rows []v5.DNSRecord}{{"answer",dns.Answers},{"authority",dns.Authorities},{"additional",dns.Additionals}}{
  for i,v:=range section.rows{
   var b []byte
   if !e.relational{b,err=json.Marshal(v);if err!=nil{return err}}
   children=append(children,child{section.name,i,v,b})
  }
 }
 c:=r.Context
 row:=[]any{at,id,ctx.SensorUUID,ctx.BatchUUID,order,segmentOrdinal,r.TimestampNS,requiredText(r.TimestampSource),
  requiredText(r.Interface),r.InterfaceIndex,e.v6OptionalText(c.Direction),c.VLANID,e.v6OptionalText(c.Zone),e.v6OptionalText(c.NetworkName),e.v6OptionalText(c.SVI),
  e.v6OptionalText(n.Family),e.v6OptionalText(n.Protocol),sip,dip,projectPort(n.Protocol,sport),projectPort(n.Protocol,dport),
  sm,dm,e.v6OptionalText(r.Ethernet.EtherType),int(r.CapturedLength),e.v6OptionalText(dns.MessageType),e.v6OptionalText(dns.QueryName),e.v6OptionalText(dns.QueryType),
  tls.ClientHelloObserved,e.v6OptionalText(tls.SNI),e.v6OptionalText(arp),c.KernelOffloadSuspected,e.rawCell(raw)}
 if e.relational {
  extra,err:=e.relationalObservationExtras(r,unknown,noRecord);if err!=nil{return err}
  row=append(row,extra...)
 }
 if err=e.add("sensor_observation",row...);err!=nil{return err}
 for i,q:=range dns.Questions{if err=e.add("sensor_dns_question",at,id,i,q.Name,q.Type);err!=nil{return err}}
 for _,v:=range children{
  x:=v.record
  class,value:=null(x.Class),null(x.Value)
  if e.relational{class,value=x.Class,x.Value}
  if err=e.add("sensor_dns_record",at,id,v.section,v.ordinal,x.Name,x.Type,class,int64(x.TTL),value,v.raw);err!=nil{return err}
 }
 if e.relational&&r.Enrichment!=nil {
  for side,rows:=range [][]v5.NameRecord{r.Enrichment.SourceNames,r.Enrichment.DestinationNames}{
   for i,n:=range rows{
    if err=e.add("sensor_enrichment_name",at,id,side+1,i,n.ObservedAt.UTC().Truncate(time.Second),n.ObservedAt.Nanosecond(),n.Source,n.Value);err!=nil{return err}
   }
  }
 }
 if e.Count==0||at.Before(e.First){e.First=at}
 if e.Count==0||at.After(e.Last){e.Last=at}
 e.Count++
 return nil
}
