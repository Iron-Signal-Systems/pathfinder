package observation

// Compatibility aliases preserve the existing sensor-facing API. Wire
// definitions and initialization live only in the shared contract module.
import wire "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"

const (
 SchemaVersion=wire.SchemaVersion
 TimestampSourceKernelSoftwareNS=wire.TimestampSourceKernelSoftwareNS
 TimestampSourceUserspaceFallback=wire.TimestampSourceUserspaceFallback
 ValueNoRecord=wire.ValueNoRecord
 ValueNotKnown=wire.ValueNotKnown
)
type ARP=wire.ARP
type Context=wire.Context
type DNS=wire.DNS
type DNSEDNS=wire.DNSEDNS
type DNSQuestion=wire.DNSQuestion
type DNSRecord=wire.DNSRecord
type TLS=wire.TLS
type Enrichment=wire.Enrichment
type Ethernet=wire.Ethernet
type NameRecord=wire.NameRecord
type Network=wire.Network
type Observation=wire.Observation
type Observed=wire.Observed
type Transport=wire.Transport
func New() Observation{return wire.New()}
