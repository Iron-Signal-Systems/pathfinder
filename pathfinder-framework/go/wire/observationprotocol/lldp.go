package observationprotocol

// LLDP preserves ordered advertisements rather than merging identity claims.
type LLDP struct {
 State DecodeState `json:"state"`
 TLVs []LLDPTLV `json:"tlvs"`
}
type LLDPTLV struct {
 Type uint8 `json:"type"`
 Length uint16 `json:"length"`
 State DecodeState `json:"state"`
 Identifier *LLDPIdentifier `json:"identifier,omitempty"`
 Text *string `json:"text,omitempty"`
 TextHex *string `json:"text_hex,omitempty"`
 TTLSeconds *uint16 `json:"ttl_seconds,omitempty"`
 Capabilities *LLDPCapabilities `json:"capabilities,omitempty"`
 Management *LLDPManagement `json:"management,omitempty"`
 Organization *LLDPOrganization `json:"organization,omitempty"`
}
type LLDPIdentifier struct {
 Subtype uint8 `json:"subtype"`
 ValueHex string `json:"value_hex"`
 MAC *string `json:"mac,omitempty"`
 IP *string `json:"ip,omitempty"`
 Text *string `json:"text,omitempty"`
}
type LLDPCapabilities struct {
 Supported uint16 `json:"supported"`
 Enabled uint16 `json:"enabled"`
}
type LLDPManagement struct {
 AddressFamily uint8 `json:"address_family"`
 AddressHex string `json:"address_hex"`
 IP *string `json:"ip,omitempty"`
 InterfaceSubtype uint8 `json:"interface_subtype"`
 InterfaceNumber uint32 `json:"interface_number"`
 OIDHex string `json:"oid_hex"`
}
type LLDPOrganization struct {
 OUI uint32 `json:"oui"`
 Subtype uint8 `json:"subtype"`
 PortVLAN *uint16 `json:"port_vlan,omitempty"`
 MEDCapabilities *uint16 `json:"med_capabilities,omitempty"`
 MEDDeviceClass *uint8 `json:"med_device_class,omitempty"`
 MEDPolicy *LLDPMEDPolicy `json:"med_policy,omitempty"`
}
type LLDPMEDPolicy struct {
 Application uint8 `json:"application"`
 Unknown bool `json:"unknown"`
 Tagged bool `json:"tagged"`
 Reserved bool `json:"reserved"`
 VLAN uint16 `json:"vlan"`
 Priority uint8 `json:"priority"`
 DSCP uint8 `json:"dscp"`
}
