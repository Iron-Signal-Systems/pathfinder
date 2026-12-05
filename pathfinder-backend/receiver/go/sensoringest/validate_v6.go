package sensoringest

import(
 "fmt"
 "time"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
)

// ValidateV6Observation is the explicit V6 development contract. Default
// Validate remains V5-only until the C1 versioned admission gate is ready.
func ValidateV6Observation(raw []byte,expectedSensorID string)(Record,error){
 r,err:=v6.DecodeResolved(raw,"")
 if err!=nil{return Record{},fmt.Errorf("%w: invalid V6 observation: %v",ErrMalformed,err)}
 if expectedSensorID!=""&&r.SensorID!=expectedSensorID{return Record{},ErrSensorMismatch}
 return Record{Stream:Observations,SchemaVersion:v6.Version,ObservedAt:time.Unix(0,r.TimestampNS).UTC(),SensorID:r.SensorID},nil
}
