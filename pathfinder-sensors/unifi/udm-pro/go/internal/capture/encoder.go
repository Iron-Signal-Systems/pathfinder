package capture

import (
 "encoding/json"
 "fmt"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/observation"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/observationv6"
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

// Select the append path once. The capture loop owns the buffer and may reuse
// it only after the synchronous io.Writer.Write call returns.
func observationAppendEncoder(version string)(func([]byte,observation.Observation)([]byte,error),error){
 switch version{
 case "",observation.SchemaVersion:return func(_ []byte,o observation.Observation)([]byte,error){return json.Marshal(o)},nil
 case observationv6.Version:return observationv6.AppendEncode,nil
 default:return nil,fmt.Errorf("unsupported observation schema %q",version)
 }
}
