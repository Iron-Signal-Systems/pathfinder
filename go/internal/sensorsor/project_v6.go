package sensorsor

import(
 "encoding/json"
 "fmt"
 "time"
 v5 "github.com/Iron-Signal-Systems/pathfinder/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/wire/observationv6"
)

// AppendV6Native projects canonical V6 directly. Explicit development
// entry point: live receiver and C1 admission remain closed until the
// complete versioned backend and verifier are tested. Retain original
// compact source JSON in raw_record, never synthesize a V5 parent.
func(e *Evidence) AppendV6Native(ctx Context,segmentOrdinal int64,raw []byte,expectedSensor string)error{
 if !e.IsNative(){return fmt.Errorf("V6 requires native evidence")}
 order:=ctx.StartOrdinal+e.Count
 if order<1||segmentOrdinal<1{return fmt.Errorf("invalid source ordinals")}
 r,err:=v6.DecodeResolved(raw,expectedSensor);if err!=nil{return err}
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
   b,err:=json.Marshal(v);if err!=nil{return err}
   children=append(children,child{section.name,i,v,b})
  }
 }
 c:=r.Context
 if err=e.add("sensor_observation",at,id,ctx.SensorUUID,ctx.BatchUUID,order,segmentOrdinal,r.TimestampNS,requiredText(r.TimestampSource),
  requiredText(r.Interface),r.InterfaceIndex,null(c.Direction),c.VLANID,null(c.Zone),null(c.NetworkName),null(c.SVI),
  null(n.Family),null(n.Protocol),sip,dip,projectPort(n.Protocol,sport),projectPort(n.Protocol,dport),
  sm,dm,null(r.Ethernet.EtherType),int(r.CapturedLength),null(dns.MessageType),null(dns.QueryName),null(dns.QueryType),
  tls.ClientHelloObserved,null(tls.SNI),null(arp),c.KernelOffloadSuspected,e.rawCell(raw));err!=nil{return err}
 for i,q:=range dns.Questions{if err=e.add("sensor_dns_question",at,id,i,q.Name,q.Type);err!=nil{return err}}
 for _,v:=range children{
  x:=v.record
  if err=e.add("sensor_dns_record",at,id,v.section,v.ordinal,x.Name,x.Type,null(x.Class),int64(x.TTL),null(x.Value),v.raw);err!=nil{return err}
 }
 if e.Count==0||at.Before(e.First){e.First=at}
 if e.Count==0||at.After(e.Last){e.Last=at}
 e.Count++
 return nil
}
