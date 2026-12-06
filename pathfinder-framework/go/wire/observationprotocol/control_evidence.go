package observationprotocol

// ControlEvidence is the sparse wire extension candidate. Generic Ethernet,
// IP and transport fields remain in the base record. Raw VLAN tag words
// retain TPID, DEI, exact order and priority-tagged VLAN zero; the legacy
// outer VLAN ID/priority projection is not a substitute for those facts.
type ControlEvidence struct {
 FrameState DecodeState `json:"frame_state,omitempty"`
 VLANs []VLANTag `json:"vlans,omitempty"`
 Fragment *IPFragment `json:"fragment,omitempty"`
 SpanningTree *SpanningTree `json:"spanning_tree,omitempty"`
 CDP *CDP `json:"cdp,omitempty"`
 LLDP *LLDP `json:"lldp,omitempty"`
 DHCPv4 *DHCPv4 `json:"dhcpv4,omitempty"`
 DHCPv6 *DHCPv6 `json:"dhcpv6,omitempty"`
 ND *NeighborDiscovery `json:"nd,omitempty"`
 EAPOL *EAPOL `json:"eapol,omitempty"`
 RADIUS *RADIUS `json:"radius,omitempty"`
 LocalName *LocalName `json:"local_name,omitempty"`
 EIGRP *EIGRP `json:"eigrp,omitempty"`
 OSPF *OSPF `json:"ospf,omitempty"`
 IGMP *IGMP `json:"igmp,omitempty"`
 SlowProtocol *SlowProtocol `json:"slow_protocol,omitempty"`
}

// ControlFromFrame borrows already-owned decoded evidence, without
// copying collections. Ordinary complete untagged packets return nil.
func ControlFromFrame(r FrameProtocols) *ControlEvidence {
 if r.State==Complete&&len(r.VLANs)==0&&r.Fragment==nil&&r.SpanningTree==nil&&r.CDP==nil&&r.LLDP==nil&&r.DHCPv4==nil&&r.DHCPv6==nil&&r.ND==nil&&r.EAPOL==nil&&r.RADIUS==nil&&r.LocalName==nil&&r.EIGRP==nil&&r.OSPF==nil&&r.IGMP==nil&&r.SlowProtocol==nil{return nil}
 s:=r.State;if s==Complete{s=""}
 return &ControlEvidence{FrameState:s,VLANs:r.VLANs,Fragment:r.Fragment,SpanningTree:r.SpanningTree,CDP:r.CDP,LLDP:r.LLDP,DHCPv4:r.DHCPv4,DHCPv6:r.DHCPv6,ND:r.ND,EAPOL:r.EAPOL,RADIUS:r.RADIUS,LocalName:r.LocalName,EIGRP:r.EIGRP,OSPF:r.OSPF,IGMP:r.IGMP,SlowProtocol:r.SlowProtocol}
}
