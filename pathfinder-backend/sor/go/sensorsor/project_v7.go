package sensorsor

import (
 "encoding/hex"
 "fmt"
 "net"
 "net/netip"
 "sort"
 "time"
 protocol "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationprotocol"
 v7 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv7"
)

// AppendV7Candidate is an isolated native projection entry point. A caller
// must discard the entire projection window on any error, just as for V6.
// Not registered in the live batch writer or catalog until A/B and custody
// acceptance are complete.
func(e *Evidence) AppendV7Candidate(ctx Context,segmentOrdinal int64,raw []byte,expectedSensor string,validator *v7.Validator)error{
 if !e.IsRelational()||validator==nil{return fmt.Errorf("V7 requires relational candidate and worker-local validator")}
 order:=ctx.StartOrdinal+e.Count
 if order<1||segmentOrdinal<1{return fmt.Errorf("invalid source ordinals")}
 r,err:=validator.Decode(raw,expectedSensor);if err!=nil{return err}
 return e.appendV7Resolved(ctx,segmentOrdinal,raw,r)
}

// B uses its own source decode and standard JSON oracle. For now both
// sides share the typed field mapping, as with V6. An independent
// mapping/roundtrip audit is required before candidate proof admission.
func(e *Evidence) AppendVerifiedV7Candidate(ctx Context,segmentOrdinal int64,raw []byte,expectedSensor string)error{
 if !e.IsRelational(){return fmt.Errorf("V7 B requires relational evidence")}
 r,err:=v7.DecodeVerifiedResolved(raw,expectedSensor);if err!=nil{return err}
 return e.appendV7Resolved(ctx,segmentOrdinal,raw,r)
}
func(e *Evidence) appendV7Resolved(ctx Context,segmentOrdinal int64,raw []byte,r v7.ResolvedRecord)error{
 order:=ctx.StartOrdinal+e.Count
 if order<1||segmentOrdinal<1{return fmt.Errorf("invalid source ordinals")}
 if r.Control!=nil{
  p:=controlProjector{e:e,at:time.Unix(0,r.Base.TimestampNS).UTC(),id:sourceRecordID(ctx.BatchUUID,order)}
  p.project(r.Control)
  if p.err!=nil{return p.err}
 }
 return e.appendResolvedObservation(ctx,segmentOrdinal,raw,r.Base,r.UnknownText,r.NoRecordText)
}

type controlProjector struct{
 e *Evidence
 at time.Time
 id string
 err error
}
func(p *controlProjector) add(table string,row []any){
 if p.err!=nil{return}
 cols:=candidateControlSchema[table]
 if len(cols)==0||len(cols)!=len(row){p.err=fmt.Errorf("candidate %s row width mismatch",table);return}
 dest:=p.e.Tables[table]
 if dest==nil{dest=&Columns{Table:table,Names:cols};p.e.Tables[table]=dest}
 dest.NativeRows=append(dest.NativeRows,row)
}
func nilIf(ok bool,f func()any)any{if !ok{return nil};return f()}
func requiredCount[T any](v []T)any{if v==nil{return nil};return len(v)}
func optionalBytes(v []byte)any{if len(v)==0{return nil};return v}
func uint16Array(v []uint16)any{if len(v)==0{return nil};a:=make([]int32,len(v));for i,x:=range v{a[i]=int32(x)};return a}
func textBytes(v []string,omit bool)any{
 if v==nil||omit&&len(v)==0{return nil}
 a:=make([][]byte,len(v));for i,x:=range v{a[i]=[]byte(x)};return a
}
func(p *controlProjector) hex(s string)any{
 x,err:=hex.DecodeString(s)
 if err!=nil||hex.EncodeToString(x)!=s{if p.err==nil{p.err=fmt.Errorf("invalid canonical protocol hex")};return nil}
 return x
}
func(p *controlProjector) ip(s string)any{
 x,err:=netip.ParseAddr(s)
 if err!=nil||x.Zone()!=""||x.String()!=s{if p.err==nil{p.err=fmt.Errorf("invalid canonical protocol IP %q",s)};return nil}
 return x
}
func(p *controlProjector) mac(s string)any{
 x,err:=net.ParseMAC(s)
 if err!=nil||len(x)!=6||x.String()!=s{if p.err==nil{p.err=fmt.Errorf("invalid canonical protocol MAC %q",s)};return nil}
 return x
}
func(p *controlProjector) ips(v []string,omit bool)any{
 if v==nil||omit&&len(v)==0{return nil}
 a:=make([]netip.Addr,len(v))
 for i,s:=range v{x:=p.ip(s);if x==nil{return nil};a[i]=x.(netip.Addr)}
 return a
}
func(p *controlProjector) project(c *protocol.ControlEvidence){
 var state,kind any
 if c.FrameState!=""{state=string(c.FrameState)}
 switch{
 case c.SpanningTree!=nil:kind="stp"
 case c.CDP!=nil:kind="cdp"
 case c.LLDP!=nil:kind="lldp"
 case c.DHCPv4!=nil:kind="dhcp_v4"
 case c.DHCPv6!=nil:kind="dhcp_v6"
 case c.ND!=nil:kind="nd"
 case c.EAPOL!=nil:kind="eapol"
 case c.RADIUS!=nil:kind="radius"
 case c.LocalName!=nil:kind=c.LocalName.Protocol
 case c.EIGRP!=nil:kind="eigrp"
 case c.OSPF!=nil:kind="ospf"
 case c.IGMP!=nil:kind="igmp"
 case c.SlowProtocol!=nil:kind="lacp"
 }
 p.add("sensor_observation_control",[]any{p.at,p.id,state,len(c.VLANs),c.Fragment!=nil,kind})
 for i,x:=range c.VLANs{p.project_vlan_tag(x,i)}
 if x:=c.Fragment;x!=nil{p.project_fragment(*x)}
 if x:=c.SpanningTree;x!=nil{p.project_stp(*x)}
 if x:=c.CDP;x!=nil{p.project_cdp(*x)}
 if x:=c.LLDP;x!=nil{p.project_lldp(*x)}
 if x:=c.DHCPv4;x!=nil{p.project_dhcp_v4(*x)}
 if x:=c.DHCPv6;x!=nil{
  // The recursive traversal interleaves relay message options with the
  // outer message's later siblings. Normalize only this observation's
  // option rows to the SQL cursor order, without sorting the entire window.
  const table="sensor_observation_dhcp_v6_option"
  start:=p.e.Tables[table].RowCount()
  next:=0;p.dhcpMessage(*x,&next,nil,nil,0)
  if p.err==nil&&p.e.Tables[table]!=nil{
   rows:=p.e.Tables[table].NativeRows[start:]
   sort.Slice(rows,func(i,j int)bool{
    a,b:=rows[i],rows[j]
    if a[2].(int)!=b[2].(int){return a[2].(int)<b[2].(int)}
    return a[3].(int)<b[3].(int)
   })
  }
 }
 if x:=c.ND;x!=nil{p.project_nd(*x)}
 if x:=c.EAPOL;x!=nil{p.project_eapol(*x)}
 if x:=c.RADIUS;x!=nil{p.project_radius(*x)}
 if x:=c.LocalName;x!=nil{if x.Protocol=="llmnr"{p.project_llmnr(*x)}else{p.project_nbns(*x)}}
 if x:=c.EIGRP;x!=nil{p.project_eigrp(*x)}
 if x:=c.OSPF;x!=nil{p.project_ospf(*x)}
 if x:=c.IGMP;x!=nil{p.project_igmp(*x)}
 if x:=c.SlowProtocol;x!=nil{p.project_lacp(*x)}
}
func intPtr[T ~uint8|~uint16|~uint32](v *T)any{if v==nil{return nil};return int64(*v)}
func(p *controlProjector) dhcpMessage(v protocol.DHCPv6,next *int,parentMessage,parentOption any,depth int){
 if p.err!=nil{return}
 if depth>17{p.err=fmt.Errorf("DHCPv6 projection depth");return}
 m:=*next;*next=m+1
 var hops,link,peer any
 if x:=v.Relay;x!=nil{hops=int(x.HopCount);link=p.ip(x.LinkAddress);peer=p.ip(x.PeerAddress)}
 p.add("sensor_observation_dhcp_v6",[]any{p.at,p.id,m,parentMessage,parentOption,string(v.State),intPtr(v.MessageType),intPtr(v.TransactionID),v.Relay!=nil,hops,link,peer,requiredCount(v.Options)})
 option:=0
 p.dhcpOptions(v.Options,m,nil,&option,next,depth)
}
func(p *controlProjector) dhcpOptions(v []protocol.DHCPv6Option,m int,parent any,option,next *int,depth int){
 if p.err!=nil||len(v)==0{return}
 if depth>17{p.err=fmt.Errorf("DHCPv6 option projection depth");return}
 for i,x:=range v{
  o:=*option;*option=o+1
  var id any;if x.IdentifierHex!=nil{id=p.hex(*x.IdentifierHex)}
  p.add("sensor_observation_dhcp_v6_option",[]any{p.at,p.id,m,o,parent,i,int(x.Code),int(x.Length),string(x.State),id,intPtr(x.IAID),intPtr(x.T1),intPtr(x.T2),intPtr(x.PreferredLifetime),intPtr(x.ValidLifetime),intPtr(x.PrefixLength),p.ips(x.Addresses,true),intPtr(x.StatusCode),uint16Array(x.RequestedOptions),len(x.Children),x.RelayMessage!=nil})
  p.dhcpOptions(x.Children,m,o,option,next,depth+1)
  if x.RelayMessage!=nil{p.dhcpMessage(*x.RelayMessage,next,m,o,depth+1)}
 }
}
