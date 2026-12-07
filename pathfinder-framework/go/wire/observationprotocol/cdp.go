package observationprotocol

// CDP records advertised facts, not verified device identity.
type CDP struct {
 State DecodeState `json:"state"`
 Header *CDPHeader `json:"header,omitempty"`
 TLVs []CDPTLV `json:"tlvs"`
}
type CDPHeader struct {
 Version uint8 `json:"version"`
 TTLSeconds uint8 `json:"ttl_seconds"`
 Checksum uint16 `json:"checksum"`
}
type CDPTLV struct {
 Type uint16 `json:"type"`
 Length uint16 `json:"length"`
 State DecodeState `json:"state"`
 Text *string `json:"text,omitempty"`
 TextHex *string `json:"text_hex,omitempty"`
 Capabilities *uint32 `json:"capabilities,omitempty"`
 NativeVLAN *uint16 `json:"native_vlan,omitempty"`
 Duplex *uint8 `json:"duplex,omitempty"`
 MTU *uint32 `json:"mtu,omitempty"`
 AddressCount *uint32 `json:"address_count,omitempty"`
 Addresses []CDPAddress `json:"addresses,omitempty"`
}
type CDPAddress struct {
 ProtocolType uint8 `json:"protocol_type"`
 ProtocolHex string `json:"protocol_hex"`
 AddressLength uint16 `json:"address_length"`
 IP *string `json:"ip,omitempty"`
 State DecodeState `json:"state"`
}
