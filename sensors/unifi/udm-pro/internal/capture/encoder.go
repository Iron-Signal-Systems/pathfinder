package capture

import (
 "encoding/json"
 "fmt"
 "github.com/Iron-Signal-Systems/pathfinder/sensors/unifi/udm-pro/internal/observation"
 "github.com/Iron-Signal-Systems/pathfinder/sensors/unifi/udm-pro/internal/observationv6"
)

type encodeObservation func(observation.Observation)([]byte,error)

// Select once before opening any capture socket, not for every packet.
func observationEncoder(version string)(encodeObservation,error){
 switch version{
 case "",observation.SchemaVersion:
  return func(o observation.Observation)([]byte,error){return json.Marshal(o)},nil
 case observationv6.Version:return observationv6.Encode,nil
 default:return nil,fmt.Errorf("unsupported observation schema %q",version)
 }
}
