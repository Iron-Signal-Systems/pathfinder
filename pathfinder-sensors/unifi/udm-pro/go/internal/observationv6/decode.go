package observationv6
import(
 wire "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/observation"
)
func DecodeCanonical(raw []byte,expectedSensorID string)(Record,v5.Observation,error){
 return wire.DecodeCanonical(raw,expectedSensorID)
}
