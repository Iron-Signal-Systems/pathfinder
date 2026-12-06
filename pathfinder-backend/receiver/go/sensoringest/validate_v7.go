package sensoringest
import(
 "fmt"
 "time"
 v7 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv7"
)

// ValidateV7Observation is an explicit candidate validation entry point.
// It is deliberately NOT wired into READY or managed batch admission
// until SoR A/B can persist and prove every field. No custody receipt
// may be issued solely on the basis of this candidate validator.
func ValidateV7Observation(raw []byte,expectedSensorID string)(Record,error){
 var validator v7.Validator
 return validateV7With(&validator,raw,expectedSensorID)
}
func validateV7With(v *v7.Validator,raw []byte,expectedSensorID string)(Record,error){
 r,err:=v.Decode(raw,"")
 if err!=nil{return Record{},fmt.Errorf("%w: invalid V7 observation: %v",ErrMalformed,err)}
 if expectedSensorID!=""&&r.Base.SensorID!=expectedSensorID{return Record{},ErrSensorMismatch}
 return Record{Stream:Observations,SchemaVersion:v7.Version,ObservedAt:time.Unix(0,r.Base.TimestampNS).UTC(),SensorID:r.Base.SensorID},nil
}
