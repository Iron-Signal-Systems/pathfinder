package sensorc1

import (
 "testing"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
)

func TestLiveRoster(t *testing.T){
 gateway:=LiveSensor{SensorID:"Gateway",SensorUUID:"00000000-0000-0000-0000-000000000001"}
 pi:=LiveSensor{SensorID:"Pi",SensorUUID:"00000000-0000-0000-0000-000000000002"}
 o:=LiveOptions{Side:"a",Relational:true,Sensors:[]LiveSensor{gateway,pi}}
 if !o.validRoster(){t.Fatal("valid roster refused")}
 if got,ok:=o.sensorFor("Pi");!ok||got!=pi{t.Fatal("wrong sensor",got,ok)}
 if _,ok:=o.sensorFor("Unknown");ok{t.Fatal("unregistered sensor selected")}
 r:=sensoringest.ReadyReceipt{CustodyReceipt:sensoringest.CustodyReceipt{SensorID:"Pi"}}
 actual,e:=liveMarker(o,r);if e!=nil{t.Fatal(e)}
 single:=LiveOptions{Side:"a",Sensor:pi}
 expected,e:=liveMarker(single,r);if e!=nil||string(actual)!=string(expected){t.Fatal("marker identity changed",e)}
 o.Sensors=append(o.Sensors,LiveSensor{SensorID:"Other",SensorUUID:pi.SensorUUID})
 if o.validRoster(){t.Fatal("duplicate UUID accepted")}
 o.Sensors=[]LiveSensor{gateway,pi};o.Sensor=gateway
 if o.validRoster(){t.Fatal("ambiguous legacy and roster accepted")}
 o.Sensor=LiveSensor{};o.Sensors=[]LiveSensor{gateway,gateway}
 if o.validRoster(){t.Fatal("duplicate sensor accepted")}
}
