package sensoringest

import(
 "fmt"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wireless"
)
const WiFi Stream="wifi"
const Bluetooth Stream="bluetooth"
func IsWireless(s Stream)bool{return s==WiFi||s==Bluetooth}

// Explicit wireless validation is deliberately separate from legacy Validate.
func ValidateWireless(stream Stream,raw []byte,expectedSensor string)(Record,error){
 r:=Record{Stream:stream,SchemaVersion:wireless.Version}
 switch stream{
 case WiFi:
  v,err:=wireless.DecodeWiFi(raw);if err!=nil{return Record{},fmt.Errorf("%w: %v",ErrMalformed,err)}
  r.SensorID=v.SensorID;r.ObservedAt=v.Evidence.ReadAt
 case Bluetooth:
  v,err:=wireless.DecodeBluetooth(raw);if err!=nil{return Record{},fmt.Errorf("%w: %v",ErrMalformed,err)}
  r.SensorID=v.SensorID;r.ObservedAt=v.Evidence.ObservedAt
 default:return Record{},ErrUnsupported
 }
 if expectedSensor==""||r.SensorID!=expectedSensor{return Record{},ErrSensorMismatch}
 return r,nil
}
