// Package observationprotocol contains candidate typed packet evidence
// shared by sensors and the future wire/SoR implementation.
// These types are not yet admitted by the deployed observation schema.
package observationprotocol

type DecodeState string

const (
	Complete DecodeState = "complete"
	Truncated DecodeState = "truncated"
	Malformed DecodeState = "malformed"
	Unsupported DecodeState = "unsupported"
)

// BridgeID preserves the entire observed 16-bit priority/system-ID
// word and the six-byte MAC. It does not infer the network VLAN.
type BridgeID struct {
	PrioritySystemID uint16 `json:"priority_system_id"`
	MAC string `json:"mac"`
}

type BPDUHeader struct {
	ProtocolID uint16 `json:"protocol_id"`
	Version uint8 `json:"version"`
	Type uint8 `json:"type"`
}

// All timer values are exact wire units of 1/256 second.
type BPDUConfiguration struct {
	Flags uint8 `json:"flags"`
	Root BridgeID `json:"root"`
	RootPathCost uint32 `json:"root_path_cost"`
	Bridge BridgeID `json:"bridge"`
	PortID uint16 `json:"port_id"`
	MessageAge uint16 `json:"message_age_256s"`
	MaxAge uint16 `json:"max_age_256s"`
	HelloTime uint16 `json:"hello_time_256s"`
	ForwardDelay uint16 `json:"forward_delay_256s"`
}

type SpanningTree struct {
	Encapsulation string `json:"encapsulation"`
	State DecodeState `json:"state"`
	Header *BPDUHeader `json:"header,omitempty"`
	Configuration *BPDUConfiguration `json:"configuration,omitempty"`
	Version1Length *uint8 `json:"version1_length,omitempty"`
	MSTP *MSTP `json:"mstp,omitempty"`
	OriginatingVLAN *uint16 `json:"originating_vlan,omitempty"`
}
