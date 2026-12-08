package sensorc1

import(
 "fmt"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
)
func localSegmentVersion(stream sensoringest.Stream,declared string)(string,error){
 var historical string
 switch stream{
 case sensoringest.Observations:historical="5"
 case sensoringest.Conntrack,sensoringest.Identity,sensoringest.WiFi,sensoringest.Bluetooth:historical="1"
 case sensoringest.Health:historical="2"
 default:return "",fmt.Errorf("C1 unsupported stream %q",stream)
 }
 if declared==""||declared==historical{return historical,nil}
 if stream==sensoringest.Observations&&declared=="6"{return declared,nil}
 return "",fmt.Errorf("C1 unsupported segment profile %s/%s",stream,declared)
}
