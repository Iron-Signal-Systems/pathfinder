package sensorc1

import (
 "context"
 "fmt"
 "os"
 "path/filepath"
 "reflect"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
)

func TestLateSelection(t *testing.T){
 ready:=filepath.Join(t.TempDir(),"ready")
 if e:=os.Mkdir(ready,0750);e!=nil{t.Fatal(e)}
 s,e:=sensoringest.OpenReadyCustodyV6(ready);if e!=nil{t.Fatal(e)}
 floor:=time.Date(2026,12,5,0,0,0,0,time.UTC)
 sensor:=LiveSensor{SensorID:"test",SensorUUID:"00000000-0000-0000-0000-000000000001"}
 var raw []byte
 for _,offset:=range []time.Duration{-time.Second,time.Second,-2*time.Second,0}{
  raw=append(raw,[]byte(fmt.Sprintf(`{"observed_at":%q,"schema_version":"1","record_type":"endpoint_identity_snapshot","endpoints":[]}`+"\n",floor.Add(offset).Format(time.RFC3339Nano)))...)
 }
 b:=sensoringest.Batch{SensorID:sensor.SensorID,Stream:sensoringest.Identity,SchemaVersion:"1",BatchID:"mixed-selection",Payload:raw}
 if _,e=s.Preserve(b);e!=nil{t.Fatal(e)}
 key,e:=sensoringest.ReadyKey(b.SensorID,b.Stream,b.BatchID);if e!=nil{t.Fatal(e)}
 var ordinals []int
 got,e:=selectLateOriginal(context.Background(),ready,key,sensor,floor,func(ordinal int,_ []byte)error{ordinals=append(ordinals,ordinal);return nil})
 if e!=nil{t.Fatal(e)}
 if got.OriginalRecords!=4||got.ExpiredRecords!=2||got.RetainedRecords!=2||!reflect.DeepEqual(ordinals,[]int{2,4})||!got.RetainedFirst.Equal(floor)||!got.RetainedLast.Equal(floor.Add(time.Second)){t.Fatalf("mixed selection: %+v %v",got,ordinals)}
 replay,e:=selectLateOriginal(context.Background(),ready,key,sensor,floor,nil)
 if e!=nil||got!=replay{t.Fatalf("unstable replay: %+v %v",replay,e)}
 expired,e:=selectLateOriginal(context.Background(),ready,key,sensor,floor.Add(2*time.Second),nil)
 if e!=nil||expired.ExpiredRecords!=4||expired.RetainedRecords!=0||!expired.RetainedFirst.IsZero(){t.Fatalf("wholly expired: %+v %v",expired,e)}
 fresh,e:=selectLateOriginal(context.Background(),ready,key,sensor,floor.Add(-2*time.Second),nil)
 if e!=nil||fresh.RetainedRecords!=4||fresh.ExpiredRecords!=0||fresh.OrdinalDigest==got.OrdinalDigest{t.Fatalf("wholly retained: %+v %v",fresh,e)}
 if e=os.Chmod(filepath.Join(ready,key+".ndjson"),0640);e!=nil{t.Fatal(e)}
 if e=os.WriteFile(filepath.Join(ready,key+".ndjson"),append([]byte(nil),raw[:len(raw)-1]...),0640);e!=nil{t.Fatal(e)}
 if e=os.Chmod(filepath.Join(ready,key+".ndjson"),0440);e!=nil{t.Fatal(e)}
 if invalid,e:=selectLateOriginal(context.Background(),ready,key,sensor,floor,nil);e==nil||invalid!=(LateSelection{}){t.Fatal("corrupt original accepted",invalid,e)}
}

func TestLateSelectionV6(t *testing.T){
 ready:=filepath.Join(t.TempDir(),"ready")
 if e:=os.Mkdir(ready,0750);e!=nil{t.Fatal(e)}
 s,e:=sensoringest.OpenReadyCustodyV6(ready);if e!=nil{t.Fatal(e)}
 floor:=time.Date(2026,12,5,0,0,0,0,time.UTC)
 sensor:=LiveSensor{SensorID:"test",SensorUUID:"00000000-0000-0000-0000-000000000001"}
 var payload []byte
 for _,offset:=range []time.Duration{-time.Nanosecond,0,time.Nanosecond}{
  o:=v5.New();o.SensorID=sensor.SensorID;o.ObservedAt=floor.Add(offset);o.Observed.Network.Protocol="tcp"
  raw,e:=v6.Encode(o);if e!=nil{t.Fatal(e)}
  payload=append(payload,raw...);payload=append(payload,'\n')
 }
 batch:=sensoringest.Batch{SensorID:sensor.SensorID,Stream:sensoringest.Observations,SchemaVersion:"6",BatchID:"mixed-v6",Payload:payload}
 if _,e=s.Preserve(batch);e!=nil{t.Fatal(e)}
 key,e:=sensoringest.ReadyKey(batch.SensorID,batch.Stream,batch.BatchID);if e!=nil{t.Fatal(e)}
 var ordinals []int
 got,e:=selectLateOriginal(context.Background(),ready,key,sensor,floor,func(i int,_ []byte)error{ordinals=append(ordinals,i);return nil})
 if e!=nil||got.OriginalRecords!=3||got.ExpiredRecords!=1||got.RetainedRecords!=2||!reflect.DeepEqual(ordinals,[]int{2,3})||!got.RetainedFirst.Equal(floor)||!got.RetainedLast.Equal(floor.Add(time.Nanosecond)){t.Fatalf("exact V6 cutoff: %+v %v %v",got,ordinals,e)}
}
