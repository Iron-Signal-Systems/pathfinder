package sensorsor

import (
 "fmt"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
)

// These columns correspond to the additive typed fields in migration 0011.
// Keep the existing common projection rather than replacing the writer.
var relationalObservationColumns = []string{
 "wire_kind","wire_blocks","wire_unknown_text","wire_no_record_text",
 "ethernet_frame_format","ethernet_ieee8023_length","ethernet_llc_protocol","ethernet_vlan_id","ethernet_vlan_priority",
 "ip_dscp","ip_ecn","ip_fragmented","ip_hop_limit","ip_length",
 "tcp_flags","icmp_type","icmp_code",
 "residual_source_port","residual_destination_port","residual_tcp_flags","residual_icmp_type","residual_icmp_code",
 "arp_sender_ip","arp_sender_mac","arp_target_ip","arp_target_mac",
 "dns_authoritative","dns_recursion_available","dns_recursion_desired","dns_truncated","dns_response_code","dns_transaction_id",
 "dns_response_addresses","dns_response_names","dns_collection_null_mask",
 "dns_edns_present","dns_edns_dnssec_ok","dns_edns_extended_rcode","dns_edns_option_count","dns_edns_udp_size","dns_edns_version",
 "enrichment_collection_null_mask",
}
func(e *Evidence) relationalObservationExtras(r v6.ResolvedRecord,unknown,noRecord uint64)([]any,error){
 blocks:=0
 for i,present:=range []bool{r.Network!=nil,r.TCP!=nil,r.UDP!=nil,r.ICMP!=nil,r.Residual!=nil,r.ARP!=nil,r.DNS!=nil,r.TLS!=nil,r.Enrichment!=nil}{
  if present{blocks|=1<<i}
 }
 eth:=r.Ethernet
 out:=[]any{r.Kind,blocks,unknown,noRecord,eth.FrameFormat,int(eth.IEEE8023Length),eth.LLCProtocol,eth.VLANID,int(eth.VLANPriority)}
 ip:=make([]any,5)
 if n:=r.Network;n!=nil{ip=[]any{int(n.DSCP),int(n.ECN),n.Fragmented,int(n.HopLimit),int64(n.Length)}}
 out=append(out,ip...)
 transport:=make([]any,3)
 if t:=r.TCP;t!=nil{transport[0]=t.Flags}
 if t:=r.ICMP;t!=nil{transport[1],transport[2]=int(t.Type),int(t.Code)}
 out=append(out,transport...)
 residual:=make([]any,5)
 if t:=r.Residual;t!=nil{residual=[]any{int(t.SourcePort),int(t.DestinationPort),t.TCPFlags,int(t.ICMPType),int(t.ICMPCode)}}
 out=append(out,residual...)
 arp:=make([]any,4)
 if a:=r.ARP;a!=nil{
  var err error
  arp[0],err=e.projectIP(a.SenderIP);if err!=nil{return nil,err}
  arp[1],err=e.projectMAC(a.SenderMAC);if err!=nil{return nil,err}
  arp[2],err=e.projectIP(a.TargetIP);if err!=nil{return nil,err}
  arp[3],err=e.projectMAC(a.TargetMAC);if err!=nil{return nil,err}
 }
 out=append(out,arp...)
 dns:=make([]any,15)
 if d:=r.DNS;d!=nil{
  mask:=0
  for i,isNil:=range []bool{d.Questions==nil,d.Answers==nil,d.Authorities==nil,d.Additionals==nil,d.ResponseAddresses==nil,d.ResponseNames==nil}{if isNil{mask|=1<<i}}
  dns=[]any{d.Authoritative,d.RecursionAvailable,d.RecursionDesired,d.Truncated,d.ResponseCode,d.TransactionID,d.ResponseAddresses,d.ResponseNames,mask,
   d.EDNS.Present,d.EDNS.DNSSECOK,int(d.EDNS.ExtendedRCode),int(d.EDNS.OptionCount),int(d.EDNS.UDPSize),int(d.EDNS.Version)}
 }
 out=append(out,dns...)
 var enrichment any
 if n:=r.Enrichment;n!=nil{mask:=0;if n.SourceNames==nil{mask|=1};if n.DestinationNames==nil{mask|=2};enrichment=mask}
 out=append(out,enrichment)
 if len(out)!=len(relationalObservationColumns){return nil,fmt.Errorf("relational observation roster mismatch")}
 return out,nil
}
