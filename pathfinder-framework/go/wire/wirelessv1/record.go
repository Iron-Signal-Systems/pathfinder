// Package wirelessv1 defines bounded, typed wireless source summaries.
// It does not enable receiver admission or assert physical device identity.
package wirelessv1

const (
	Version = 1
	MaxRecordBytes = 256 << 10
	MaxChildren = 256
	MaxScopeBytes = 256
	DefaultWindowSeconds = 300
)

type Measurement struct {
	Count int64 `json:"count"`
	MinimumDBM int32 `json:"minimum_dbm"`
	MaximumDBM int32 `json:"maximum_dbm"`
	SumDBM int64 `json:"sum_dbm"`
}

// Facts is deliberately closed to the three versioned typed rosters.
type Facts interface { WiFiFacts | ClassicFacts | LEFacts }

type Record[T Facts] struct {
	SchemaVersion int `json:"schema_version"`
	SensorID string `json:"sensor_id"`
	CaptureInstance string `json:"capture_instance"`
	InterfaceName string `json:"interface_name"`
	InterfaceIndex *int32 `json:"interface_index"`
	RadioID *string `json:"radio_id"`
	CaptureMethod string `json:"capture_method"`
	TimestampSource string `json:"timestamp_source"`
	Kind string `json:"kind"`
	DecodeState string `json:"decode_state"`
	WindowStartNS int64 `json:"window_start_ns"`
	WindowSeconds int32 `json:"window_seconds"`
	FirstNS int64 `json:"first_ns"`
	LastNS int64 `json:"last_ns"`
	Count int64 `json:"count"`
	RSSI *Measurement `json:"rssi"`
	TxPower *Measurement `json:"tx_power"`
	Facts T `json:"facts"`
}

type WiFiRecord = Record[WiFiFacts]
type ClassicRecord = Record[ClassicFacts]
type LERecord = Record[LEFacts]

// Strings with a _hex suffix are canonical lowercase even-length hex.
// A nil pointer means absent; pointer to empty string means zero octets.
// Nil and empty ordered lists are distinct. No omitempty tags.
type WiFiFacts struct {
	BSSID *string `json:"bssid"`
	Transmitter *string `json:"transmitter"`
	Receiver *string `json:"receiver"`
	Source *string `json:"source"`
	Destination *string `json:"destination"`
	Station *string `json:"station"`
	SSIDHex *string `json:"ssid_hex"`
	ObservedFrequencyMHz *int32 `json:"observed_frequency_mhz"`
	AdvertisedChannel *uint8 `json:"advertised_channel"`
	ObservedChannelWidthMHz *int32 `json:"observed_channel_width_mhz"`
	FrameType *uint8 `json:"frame_type"`
	Subtype *uint8 `json:"subtype"`
	CapabilityBits *uint16 `json:"capability_bits"`
	StatusCode *uint16 `json:"status_code"`
	ListenInterval *uint16 `json:"listen_interval"`
	CurrentAP *string `json:"current_ap"`
	RSNVersion *uint16 `json:"rsn_version"`
	RSNCapabilities *uint16 `json:"rsn_capabilities"`
	GroupCipherHex *string `json:"group_cipher_hex"`
	GroupManagementCipherHex *string `json:"group_management_cipher_hex"`
	PairwiseCiphers []string `json:"pairwise_ciphers"`
	AKMSuites []string `json:"akm_suites"`
	IEDescriptors []IEDescriptor `json:"ie_descriptors"`
}

type IEDescriptor struct {
	ElementID uint8 `json:"element_id"`
	ExtensionID *uint8 `json:"extension_id"`
	DeclaredLength uint8 `json:"declared_length"`
	DecodeState string `json:"decode_state"`
}

type Address struct {
	Kind string `json:"kind"`
	ValueHex *string `json:"value_hex"`
	Namespace *string `json:"namespace"`
}

type ServiceUUID struct {
	Width uint8 `json:"uuid_width"`
	BytesHex string `json:"uuid_hex"`
}

type ADDescriptor struct {
	ADType uint8 `json:"ad_type"`
	DeclaredLength uint8 `json:"declared_length"`
	DecodeState string `json:"decode_state"`
}

type ClassicFacts struct {
	Address *Address `json:"address"`
	NameHex *string `json:"name_hex"`
	ClassOfDevice *uint32 `json:"class_of_device"`
	PageScanRepetitionMode *uint8 `json:"page_scan_repetition_mode"`
	ClockOffset *uint16 `json:"clock_offset"`
	CompanyIdentifier *uint16 `json:"company_identifier"`
	ConnectionEvent *string `json:"connection_event"`
	StatusCode *uint8 `json:"status_code"`
	ReasonCode *uint8 `json:"reason_code"`
	Services []ServiceUUID `json:"services"`
	EIRDescriptors []ADDescriptor `json:"eir_descriptors"`
}

type LEFacts struct {
	Address *Address `json:"address"`
	NameHex *string `json:"name_hex"`
	Appearance *uint16 `json:"appearance"`
	Flags *uint8 `json:"flags"`
	EventBits *uint16 `json:"event_bits"`
	PrimaryPHY *uint8 `json:"primary_phy"`
	SecondaryPHY *uint8 `json:"secondary_phy"`
	AdvertisingSID *uint8 `json:"advertising_sid"`
	PeriodicIntervalUnits *uint16 `json:"periodic_interval_units"`
	DataStatus *uint8 `json:"data_status"`
	ConnectionEvent *string `json:"connection_event"`
	StatusCode *uint8 `json:"status_code"`
	ReasonCode *uint8 `json:"reason_code"`
	Services []ServiceUUID `json:"services"`
	ManufacturerIDs []uint16 `json:"manufacturer_ids"`
	ADDescriptors []ADDescriptor `json:"ad_descriptors"`
}

// Stream identifies the typed envelope family, not an inferred device kind.
func Stream[T Facts]() string {
	var f T
	switch any(f).(type) {
	case WiFiFacts: return "wifi"
	case ClassicFacts: return "bluetooth_classic"
	case LEFacts: return "bluetooth_le"
	default: panic("unreachable wireless fact type")
	}
}
