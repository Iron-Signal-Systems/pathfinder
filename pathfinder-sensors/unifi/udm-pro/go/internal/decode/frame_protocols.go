package decode

import (
 protocol "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationprotocol"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/observationv6"
)

// FrameWithProtocols exposes the complete candidate decode to sensor
// callers and acceptance fixtures. It does not attach unadmitted fields
// to the deployed V6 wire record or change the existing live hot path.
func FrameWithProtocols(frame []byte)(v6.Record,protocol.FrameProtocols,bool){
 record,ok:=FrameV6(frame)
 return record,protocol.DecodeFrameProtocols(frame),ok
}
