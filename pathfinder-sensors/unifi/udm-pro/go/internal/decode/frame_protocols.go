package decode

import (
 "encoding/binary"
 "net"
 protocol "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationprotocol"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/observationv6"
)

// FrameWithProtocols is a candidate single-pass capture decoder. Generic
// metadata and selected application parsers share the same scalar layout.
// This is not the deployed V6 path: improved bounds, stacked VLAN and IPv6
// semantics require a new versioned admission contract.
func FrameWithProtocols(frame []byte)(v6.Record,protocol.FrameProtocols,bool){
 l:=protocol.ScanFrame(frame)
 r:=v6.Record{SchemaVersion:v6.Version,Kind:"other_l2",Ethernet:observation.Ethernet{DestinationMAC:observation.ValueNotKnown,SourceMAC:observation.ValueNotKnown,EtherType:observation.ValueNotKnown,FrameFormat:observation.ValueNotKnown,LLCProtocol:observation.ValueNoRecord}}
 if len(frame)<14{return r,protocol.DecodeScannedProtocols(frame,l),false}
 r.CapturedLength=uint32(len(frame));r.Ethernet.DestinationMAC=net.HardwareAddr(frame[:6]).String();r.Ethernet.SourceMAC=net.HardwareAddr(frame[6:12]).String()
 if l.VLANCount>0{t:=l.VLANs[0].TCI;r.Ethernet.VLANID=int(t&0xfff);r.Ethernet.VLANPriority=uint8(t>>13)}
 ext:=protocol.DecodeScannedProtocols(frame,l)
 if !l.HasEtherTypeOrLength{return r,ext,true}
 typ:=l.EtherTypeOrLength
 if typ<=1500{
  r.Ethernet.FrameFormat="ieee_802_3";r.Ethernet.EtherType=observation.ValueNoRecord;r.Ethernet.IEEE8023Length=typ
  if l.State==protocol.Complete{
   switch{case ext.SpanningTree!=nil:if ext.SpanningTree.Encapsulation=="cisco_snap"{r.Ethernet.LLCProtocol="pvst"}else{r.Ethernet.LLCProtocol="stp"}
   case ext.CDP!=nil:r.Ethernet.LLCProtocol="cdp"
   default:decodeLLCFields(frame[:l.NetworkEnd],l.NetworkOffset,&r.Ethernet)}
  }
  return r,ext,true
 }
 r.Ethernet.FrameFormat="ethernet_ii";r.Ethernet.EtherType=etherTypeName(typ)
 if typ==etherTypeARP{r.Kind="arp";decodeARPV6(frame,l.NetworkOffset,&r);return r,ext,true}
 if !l.IPHeaderPresent{return r,ext,true}
 family:="ipv4";if l.IPVersion==6{family="ipv6"}
 r.Network=&observation.Network{Family:family,SourceIP:net.IP(frame[l.SourceOffset:l.SourceOffset+l.AddressLength]).String(),DestinationIP:net.IP(frame[l.DestinationOffset:l.DestinationOffset+l.AddressLength]).String(),DSCP:l.DSCP,ECN:l.ECN,HopLimit:l.HopLimit,Length:l.IPLength,Fragmented:l.HasFragment&&(l.Fragment.More||l.Fragment.OffsetUnits!=0),Protocol:protocolName(l.IPProtocol,l.IPVersion==6)}
 selectV6Transport(&r)
 if l.HasPorts{
  if r.TCP!=nil{r.TCP.Source=l.SourcePort;r.TCP.Destination=l.DestinationPort;r.TCP.Flags=tcpFlags(l.TCPFlags)}
  if r.UDP!=nil{r.UDP.Source=l.SourcePort;r.UDP.Destination=l.DestinationPort}
 }
 if r.ICMP!=nil&&l.HasICMP{r.ICMP.Type=l.ICMPType;r.ICMP.Code=l.ICMPCode}
 if l.HasPayload{
  p:=frame[l.PayloadOffset:l.PayloadEnd]
  if r.UDP!=nil&&dnsUDPPorts(l.SourcePort,l.DestinationPort){decodeDNSV6(p,&r)}
  if r.TCP!=nil{
   if (l.SourcePort==53||l.DestinationPort==53)&&len(p)>=2{n:=int(binary.BigEndian.Uint16(p[:2]));if n>0&&len(p)-2>=n{decodeDNSV6(p[2:2+n],&r)}}
   if len(p)>0{tls:=observation.TLS{SNI:observation.ValueNoRecord};decodeTLSFields(p,&tls);if tls.ClientHelloObserved{r.TLS=&tls}}
  }
 }
 return r,ext,true
}
