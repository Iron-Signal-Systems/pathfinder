package decode

import (
 "encoding/binary"
 "fmt"
 "net"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/observationv6"
)

// FrameV6 decodes directly into the native protocol blocks. The caller
// supplies observation context and packs text state once before encoding.
// Missing protocol blocks are not initialized or allocated.
func FrameV6(frame []byte) (v6.Record, bool) {
	observed := v6.Record{SchemaVersion:v6.Version,Kind:"other_l2",
 Ethernet:observation.Ethernet{DestinationMAC:observation.ValueNotKnown,SourceMAC:observation.ValueNotKnown,EtherType:observation.ValueNotKnown,FrameFormat:observation.ValueNotKnown,LLCProtocol:observation.ValueNoRecord}}
	if len(frame) < 14 {
		return observed, false
	}

	observed.CapturedLength = uint32(len(frame))
	observed.Ethernet.DestinationMAC = net.HardwareAddr(frame[0:6]).String()
	observed.Ethernet.SourceMAC = net.HardwareAddr(frame[6:12]).String()

	offset := 14
	typeOrLength := binary.BigEndian.Uint16(frame[12:14])

	if typeOrLength == etherTypeVLAN || typeOrLength == etherTypeQinQ {
		if len(frame) < offset+4 {
			return observed, true
		}

		tci := binary.BigEndian.Uint16(frame[offset : offset+2])
		observed.Ethernet.VLANPriority = uint8((tci >> 13) & 0x7)
		observed.Ethernet.VLANID = int(tci & 0x0fff)
		typeOrLength = binary.BigEndian.Uint16(frame[offset+2 : offset+4])
		offset += 4
	}

	if typeOrLength <= ieee8023MaxLength {
		observed.Ethernet.FrameFormat = "ieee_802_3"
		observed.Ethernet.EtherType = observation.ValueNoRecord
		observed.Ethernet.IEEE8023Length = typeOrLength
		decodeLLCFields(frame, offset, &observed.Ethernet)
		return observed, true
	}

	observed.Ethernet.FrameFormat = "ethernet_ii"
	observed.Ethernet.EtherType = etherTypeName(typeOrLength)

	switch typeOrLength {
	case etherTypeIPv4:
		decodeIPv4V6(frame, offset, &observed)
	case etherTypeIPv6:
		decodeIPv6V6(frame, offset, &observed)
	case etherTypeARP:
		observed.Kind="arp"
		decodeARPV6(frame, offset, &observed)
	}

	return observed, true
}

func decodeARPV6(frame []byte, offset int, observed *v6.Record) {
	if len(frame) < offset+28 {
		return
	}

	hardwareType := binary.BigEndian.Uint16(frame[offset : offset+2])
	protocolType := binary.BigEndian.Uint16(frame[offset+2 : offset+4])
	hardwareLength := int(frame[offset+4])
	protocolLength := int(frame[offset+5])
	operation := binary.BigEndian.Uint16(frame[offset+6 : offset+8])

	if hardwareType != 1 || protocolType != etherTypeIPv4 || hardwareLength != 6 || protocolLength != 4 {
		return
	}

	observed.Network=&observation.Network{Family:"arp",Protocol:"arp",SourceIP:observation.ValueNoRecord,DestinationIP:observation.ValueNoRecord}
 observed.ARP=&observation.ARP{}

	switch operation {
	case 1:
		observed.ARP.Operation = "request"
	case 2:
		observed.ARP.Operation = "reply"
	default:
		observed.ARP.Operation = fmt.Sprintf("operation_%d", operation)
	}

	observed.ARP.SenderMAC = net.HardwareAddr(frame[offset+8 : offset+14]).String()
	observed.ARP.SenderIP = net.IP(frame[offset+14 : offset+18]).String()
	observed.ARP.TargetMAC = net.HardwareAddr(frame[offset+18 : offset+24]).String()
	observed.ARP.TargetIP = net.IP(frame[offset+24 : offset+28]).String()
}

func decodeIPv4V6(frame []byte, offset int, observed *v6.Record) {
	if len(frame) < offset+20 {
		return
	}

	versionIHL := frame[offset]
	if versionIHL>>4 != 4 {
		return
	}

	headerLength := int(versionIHL&0x0f) * 4
	if headerLength < 20 || len(frame) < offset+headerLength {
		return
	}

	dscpECN := frame[offset+1]
	fragment := binary.BigEndian.Uint16(frame[offset+6 : offset+8])
	fragmentOffset := fragment & 0x1fff
	moreFragments := fragment&0x2000 != 0
	protocolNumber := frame[offset+9]

	observed.Network=&observation.Network{Family:"ipv4"}
	observed.Network.SourceIP = net.IP(frame[offset+12 : offset+16]).String()
	observed.Network.DestinationIP = net.IP(frame[offset+16 : offset+20]).String()
	observed.Network.DSCP = dscpECN >> 2
	observed.Network.ECN = dscpECN & 0x03
	observed.Network.Fragmented = moreFragments || fragmentOffset != 0
	observed.Network.HopLimit = frame[offset+8]
	observed.Network.Length = uint32(binary.BigEndian.Uint16(frame[offset+2 : offset+4]))
	observed.Network.Protocol = protocolName(protocolNumber, false)
	selectV6Transport(observed)

	if fragmentOffset != 0 {
		return
	}

	decodeTransportV6(frame, offset+headerLength, protocolNumber, observed)
}

func decodeIPv6V6(frame []byte, offset int, observed *v6.Record) {
	if len(frame) < offset+40 {
		return
	}

	if frame[offset]>>4 != 6 {
		return
	}

	trafficClass := ((frame[offset] & 0x0f) << 4) | (frame[offset+1] >> 4)
	nextHeader := frame[offset+6]
	payloadLength := binary.BigEndian.Uint16(frame[offset+4 : offset+6])

	observed.Network=&observation.Network{Family:"ipv6"}
	observed.Network.SourceIP = net.IP(frame[offset+8 : offset+24]).String()
	observed.Network.DestinationIP = net.IP(frame[offset+24 : offset+40]).String()
	observed.Network.DSCP = trafficClass >> 2
	observed.Network.ECN = trafficClass & 0x03
	observed.Network.HopLimit = frame[offset+7]
	observed.Network.Length = uint32(payloadLength) + 40
	observed.Network.Protocol = protocolName(nextHeader, true)
	selectV6Transport(observed)

	decodeTransportV6(frame, offset+40, nextHeader, observed)
}

// Select the protocol block even for truncated or noninitial fragmented
// packets, exactly as the previous V6 conversion did.
func selectV6Transport(r *v6.Record){
 switch r.Network.Protocol{
 case "tcp":r.Kind="tcp";r.TCP=&v6.TCP{Flags:[]string{}}
 case "udp":r.Kind="udp";r.UDP=&v6.Ports{}
 case "icmp","icmpv6","ipv6-icmp":r.Kind="icmp";r.ICMP=&v6.ICMP{}
 default:r.Kind="other_ip"
 }
}
func decodeTransportV6(frame []byte, offset int, protocol uint8, observed *v6.Record) {
	switch protocol {
	case 6:
		decodeTCPV6(frame, offset, observed)
	case 17:
		decodeUDPV6(frame, offset, observed)
	case 1, 58:
		decodeICMPV6(frame, offset, observed)
	}
}

func decodeTCPV6(frame []byte, offset int, observed *v6.Record) {
	if len(frame) < offset+20 {
		return
	}

	observed.TCP.Source = binary.BigEndian.Uint16(frame[offset : offset+2])
	observed.TCP.Destination = binary.BigEndian.Uint16(frame[offset+2 : offset+4])
	observed.TCP.Flags = tcpFlags(frame[offset+13])

	headerLength := int(frame[offset+12]>>4) * 4
	if headerLength < 20 || len(frame) < offset+headerLength {
		return
	}

	payloadOffset := offset + headerLength

	if observed.TCP.Source == 53 || observed.TCP.Destination == 53 {
		if len(frame) >= payloadOffset+2 {
			messageLength := int(binary.BigEndian.Uint16(frame[payloadOffset : payloadOffset+2]))
			dnsOffset := payloadOffset + 2
			if messageLength > 0 && len(frame) >= dnsOffset+messageLength {
				decodeDNSV6(frame[dnsOffset:dnsOffset+messageLength], observed)
			}
		}
	}

	if len(frame) > payloadOffset {
		var tls observation.TLS
  tls.SNI=observation.ValueNoRecord
  decodeTLSFields(frame[payloadOffset:], &tls)
  if tls.ClientHelloObserved{observed.TLS=&tls}
	}
}

func decodeUDPV6(frame []byte, offset int, observed *v6.Record) {
	if len(frame) < offset+8 {
		return
	}

	observed.UDP.Source = binary.BigEndian.Uint16(frame[offset : offset+2])
	observed.UDP.Destination = binary.BigEndian.Uint16(frame[offset+2 : offset+4])

	if observed.UDP.Source == 53 || observed.UDP.Destination == 53 {
		udpLength := int(binary.BigEndian.Uint16(frame[offset+4 : offset+6]))
		if udpLength >= 8 && len(frame) >= offset+udpLength {
			decodeDNSV6(frame[offset+8:offset+udpLength], observed)
		}
	}
}

func decodeICMPV6(frame []byte, offset int, observed *v6.Record) {
	if len(frame) < offset+2 {
		return
	}

	observed.ICMP.Type = frame[offset]
	observed.ICMP.Code = frame[offset+1]
}

func decodeDNSV6(message []byte,r *v6.Record){
 if len(message)<12{return}
 d:=observation.DNS{Additionals:[]observation.DNSRecord{},Answers:[]observation.DNSRecord{},Authorities:[]observation.DNSRecord{},Questions:[]observation.DNSQuestion{},ResponseAddresses:[]string{},ResponseNames:[]string{},MessageType:observation.ValueNoRecord,QueryName:observation.ValueNoRecord,QueryType:observation.ValueNoRecord,ResponseCode:observation.ValueNoRecord,TransactionID:observation.ValueNoRecord}
 decodeDNSFields(message,&d)
 r.DNS=&d
}
