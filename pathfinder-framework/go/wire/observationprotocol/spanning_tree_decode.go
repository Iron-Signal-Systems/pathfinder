package observationprotocol

import (
	"encoding/binary"
	"net"
)

// DecodeSpanningTree consumes the IEEE 802.3 LLC payload, bounded by its
// declared length (not Ethernet padding). matched=false means the LLC
// header does not identify STP or Cisco PVST. The caller retains generic
// frame evidence regardless of match or decode state.
func DecodeSpanningTree(llc []byte) (r SpanningTree, matched bool) {
	switch {
	case len(llc)>=3 && llc[0]==0x42 && llc[1]==0x42 && llc[2]==3:
		r.Encapsulation="ieee_llc"
		llc=llc[3:]
	case len(llc)>=8 && llc[0]==0xaa && llc[1]==0xaa && llc[2]==3 &&
		llc[3]==0 && llc[4]==0 && llc[5]==0x0c && binary.BigEndian.Uint16(llc[6:8])==0x010b:
		r.Encapsulation="cisco_snap"
		llc=llc[8:]
	default:
		return r,false
	}
	r.State=Truncated
	if len(llc)<4 {return r,true}
	r.Header=&BPDUHeader{ProtocolID:binary.BigEndian.Uint16(llc[:2]),Version:llc[2],Type:llc[3]}
	h:=r.Header
	if h.ProtocolID!=0 {r.State=Unsupported;return r,true}
	if h.Version==0 && h.Type==0x80 {
		r.State=Complete
		// Cisco-specific TCN extensions are not interpreted yet.
		if len(llc)>4 {r.State=Unsupported}
		return r,true
	}
	mst:=h.Version==3 && h.Type==2 && r.Encapsulation=="ieee_llc"
	rapid:=(h.Version==2 && h.Type==2)||mst
	if !(h.Version==0 && h.Type==0) && !rapid {
		r.State=Unsupported
		return r,true
	}
	if len(llc)<35 {return r,true}
	r.Configuration=&BPDUConfiguration{
		Flags:llc[4],Root:decodeBridgeID(llc[5:13]),
		RootPathCost:binary.BigEndian.Uint32(llc[13:17]),
		Bridge:decodeBridgeID(llc[17:25]),PortID:binary.BigEndian.Uint16(llc[25:27]),
		MessageAge:binary.BigEndian.Uint16(llc[27:29]),MaxAge:binary.BigEndian.Uint16(llc[29:31]),
		HelloTime:binary.BigEndian.Uint16(llc[31:33]),ForwardDelay:binary.BigEndian.Uint16(llc[33:35]),
	}
	if rapid {
		if len(llc)<36 {return r,true}
		v:=llc[35];r.Version1Length=&v
		if v!=0 {r.State=Unsupported;return r,true}
	}
	if mst {r.MSTP,r.State=decodeMSTP(llc[36:]);return r,true}
	if r.Encapsulation=="ieee_llc" {
		expected:=35;if rapid{expected=36}
		r.State=Complete
		if len(llc)>expected {r.State=Unsupported}
		return r,true
	}
	// Cisco PVST uses a 36-byte base (one reserved octet for STP).
	// Parse the PVID assertion independently of the Ethernet VLAN tag.
	if len(llc)<36 {return r,true}
	tlvs:=llc[36:]
	state:=Complete
	for len(tlvs)>0 {
		if len(tlvs)<4 {r.State=Truncated;return r,true}
		typ,n:=binary.BigEndian.Uint16(tlvs[:2]),int(binary.BigEndian.Uint16(tlvs[2:4]))
		tlvs=tlvs[4:]
		if n>len(tlvs) {r.State=Truncated;return r,true}
		if typ==0 {
			if n!=2 || r.OriginatingVLAN!=nil {r.State=Malformed;return r,true}
			v:=binary.BigEndian.Uint16(tlvs[:2]);r.OriginatingVLAN=&v
		} else {state=Unsupported}
		tlvs=tlvs[n:]
	}
	if r.OriginatingVLAN==nil {r.State=Malformed;return r,true}
	r.State=state
	return r,true
}

func decodeBridgeID(b []byte) BridgeID {
	return BridgeID{PrioritySystemID:binary.BigEndian.Uint16(b[:2]),MAC:net.HardwareAddr(b[2:8]).String()}
}
