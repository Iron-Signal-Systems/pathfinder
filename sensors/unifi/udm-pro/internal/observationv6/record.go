// Package observationv6 retains the existing sensor-facing API. The
// shared module owns the protocol types, encoding and equivalence proof.
package observationv6
import(
 wire "github.com/Iron-Signal-Systems/pathfinder/wire/observationv6"
 v5 "github.com/Iron-Signal-Systems/pathfinder/sensors/unifi/udm-pro/internal/observation"
)
const Version=wire.Version
type Ports=wire.Ports
type TCP=wire.TCP
type ICMP=wire.ICMP
type Record=wire.Record
func FromV5(o v5.Observation)(Record,error){return wire.FromV5(o)}
func ToV5(r Record)(v5.Observation,error){return wire.ToV5(r)}
func Encode(o v5.Observation)([]byte,error){return wire.Encode(o)}

func AppendEncode(dst []byte,o v5.Observation)([]byte,error){return wire.AppendEncode(dst,o)}
