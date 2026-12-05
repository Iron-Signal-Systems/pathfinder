package sensorc1

import(
 "bytes"
 "context"
 "errors"
 "os"
 "path/filepath"
 "reflect"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
)

func TestLiveRelationalChunksPreserveOriginalProjection(t *testing.T){
 dir:=filepath.Join(t.TempDir(),"ready")
 if err:=os.Mkdir(dir,0750);err!=nil{t.Fatal(err)}
 if err:=os.Chmod(dir,0750);err!=nil{t.Fatal(err)}
 s,err:=sensoringest.OpenReadyCustodyV6(dir);if err!=nil{t.Fatal(err)}
 sensor:=LiveSensor{SensorID:sensorID,SensorUUID:sensorUUID}
 o:=v5.New();o.SensorID=sensorID;o.ObservedAt=time.Unix(1796390400,123).UTC();o.Observed.Network.Protocol="tcp"
 var payload []byte
 for _,i:=range []int{4,1,5,2,3}{
  o.ObservedAt=time.Unix(1796390400+int64(i),123).UTC()
  o.Observed.DNS.Questions=[]v5.DNSQuestion{{Name:"example.org",Type:"A"}}
  raw,e:=v6.Encode(o);if e!=nil{t.Fatal(e)}
  payload=append(payload,raw...);payload=append(payload,'\n')
 }
 if _,err=s.Preserve(sensoringest.Batch{SensorID:sensorID,Stream:sensoringest.Observations,SchemaVersion:"6",BatchID:"chunk",Payload:payload});err!=nil{t.Fatal(err)}
 key,err:=sensoringest.ReadyKey(sensorID,sensoringest.Observations,"chunk");if err!=nil{t.Fatal(err)}
 for _,independent:=range []bool{false,true}{
  full,e:=PrepareLiveReady(dir,key,sensor,independent,true);if e!=nil{t.Fatal(e)}
  actual:=map[string][][]any{};ordinal:=1;chunks:=0
  summary,e:=prepareLiveRelational(context.Background(),dir,key,sensor,independent,2,liveProjectionSourceBytes,func(c liveProjectionChunk)error{
   if c.First!=ordinal||c.Evidence.Count<1||c.Evidence.Count>2{t.Fatal("chunk bounds",c.First,c.Evidence.Count)}
   ordinal+=c.Evidence.Count;chunks++
   for name,rows:=range c.Evidence.Tables{actual[name]=append(actual[name],rows.NativeRows...)}
   return nil
  });if e!=nil{t.Fatal(e)}
  if chunks!=3||summary.BatchUUID!=full.BatchUUID||summary.SegmentUUID!=full.SegmentUUID||summary.SHA!=full.SHA||summary.Evidence.Count!=5||!summary.Evidence.First.Equal(full.Evidence.First)||!summary.Evidence.Last.Equal(full.Evidence.Last)||len(summary.Evidence.Tables)!=0{t.Fatal("metadata drift")}
  if len(actual)!=len(full.Evidence.Tables){t.Fatal("table drift")}
  for name,table:=range full.Evidence.Tables{if !reflect.DeepEqual(actual[name],table.NativeRows){t.Fatal("projected rows differ",name)}}
 }
 // A consumer failure must stop processing and produce no completion plan.
 sentinel:=errors.New("stop")
 if p,e:=prepareLiveRelational(context.Background(),dir,key,sensor,false,2,liveProjectionSourceBytes,func(liveProjectionChunk)error{return sentinel});!errors.Is(e,sentinel)||p.Evidence!=nil{t.Fatal("consumer failure",e)}
 // Corruption after prior provisional callbacks still fails the original.
 path:=filepath.Join(dir,key+".ndjson")
 if err=os.Chmod(path,0600);err!=nil{t.Fatal(err)}
 changed:=bytes.ReplaceAll(payload,[]byte("example.org"),[]byte("example.net"))
 if bytes.Equal(payload,changed){t.Fatal("fixture missing name")}
 if err=os.WriteFile(path,changed,0600);err!=nil{t.Fatal(err)}
 if err=os.Chmod(path,0440);err!=nil{t.Fatal(err)}
 calls:=0
 if p,e:=prepareLiveRelational(context.Background(),dir,key,sensor,false,2,liveProjectionSourceBytes,func(liveProjectionChunk)error{calls++;return nil});e==nil||p.Evidence!=nil||calls==0{t.Fatal("corrupted source completion",calls,e)}
}
