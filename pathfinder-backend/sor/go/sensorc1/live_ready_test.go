package sensorc1

import(
 "encoding/json"
 "os"
 "path/filepath"
 "reflect"
 "testing"
 "time"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
)
func TestLiveReadyWithoutArchiveRoster(t *testing.T){
 dir:=filepath.Join(t.TempDir(),"ready")
 if err:=os.Mkdir(dir,0750);err!=nil{t.Fatal(err)}
 if err:=os.Chmod(dir,0750);err!=nil{t.Fatal(err)}
 store,err:=sensoringest.OpenReadyCustodyV6(dir);if err!=nil{t.Fatal(err)}
 sensor:=LiveSensor{SensorID:sensorID,SensorUUID:sensorUUID}
 o:=v5.New();o.SensorID=sensorID;o.ObservedAt=time.Unix(1796390400,123456789).UTC()
 o.Observed.Network.Protocol="tcp";o.Observed.DNS.Questions=[]v5.DNSQuestion{{Name:"example.org",Type:"A"}}
 raw,err:=v6.Encode(o);if err!=nil{t.Fatal(err)}
 payload:=append(append([]byte{},raw...),'\n')
 var firstSegment,firstBatch string
 for _,id:=range []string{"live-a","live-b"}{
  batch:=sensoringest.Batch{SensorID:sensorID,Stream:sensoringest.Observations,SchemaVersion:"6",BatchID:id,Payload:payload}
  if _,err=store.Preserve(batch);err!=nil{t.Fatal(err)}
  key,err:=sensoringest.ReadyKey(sensorID,batch.Stream,id);if err!=nil{t.Fatal(err)}
  a,err:=PrepareLiveReady(dir,key,sensor,false);if err!=nil{t.Fatal(err)}
  b,err:=PrepareLiveReady(dir,key,sensor,true);if err!=nil{t.Fatal(err)}
  if a.BatchUUID!=b.BatchUUID||a.SegmentUUID!=b.SegmentUUID||a.SHA!=b.SHA||!reflect.DeepEqual(a.Evidence.Tables,b.Evidence.Tables){t.Fatal("independent projection differs")}
  if firstSegment==""{firstSegment=a.SegmentUUID;firstBatch=a.BatchUUID}else if firstSegment!=a.SegmentUUID||firstBatch==a.BatchUUID{t.Fatal("content vs wire identity changed")}
  wrong:=sensor;wrong.SensorID="different"
  if _,err=PrepareLiveReady(dir,key,wrong,false);err==nil{t.Fatal("wrong sensor admitted")}
 }
 legacy,err:=json.Marshal(o);if err!=nil{t.Fatal(err)}
 if _,err=store.Preserve(sensoringest.Batch{SensorID:sensorID,Stream:sensoringest.Observations,SchemaVersion:"5",BatchID:"old",Payload:append(legacy,'\n')});err!=nil{t.Fatal(err)}
 key,err:=sensoringest.ReadyKey(sensorID,sensoringest.Observations,"old");if err!=nil{t.Fatal(err)}
 if _,err=PrepareLiveReady(dir,key,sensor,false);err==nil{t.Fatal("managed V5 admitted")}
}
