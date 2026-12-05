package sensoringest

import(
 "bytes"
 "encoding/json"
 "errors"
 "os"
 "path/filepath"
 "testing"
 "time"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
)
func TestV6ReadyAdmissionAndReplay(t *testing.T){
 dir:=filepath.Join(t.TempDir(),"ready")
 if err:=os.Mkdir(dir,0750);err!=nil{t.Fatal(err)}
 if err:=os.Chmod(dir,0750);err!=nil{t.Fatal(err)}
 o:=v5.New();o.SensorID="sensor-a";o.ObservedAt=time.Unix(1796390400,123456789).UTC();o.Observed.Network.Protocol="tcp"
 raw,err:=v6.Encode(o);if err!=nil{t.Fatal(err)}
 raw=append(raw,'\n')
 b:=Batch{SensorID:o.SensorID,Stream:Observations,SchemaVersion:"6",BatchID:"v6-a",Payload:raw}
 defaultStore,err:=OpenReadyCustody(dir);if err!=nil{t.Fatal(err)}
 if _,err=defaultStore.Preserve(b);!errors.Is(err,ErrUnsupported){t.Fatal("default admission opened",err)}
 s,err:=OpenReadyCustodyV6(dir);if err!=nil{t.Fatal(err)}
 for _,bad:=range []Batch{
  {SensorID:"wrong",Stream:Observations,SchemaVersion:"6",BatchID:"wrong",Payload:raw},
  {SensorID:o.SensorID,Stream:Observations,SchemaVersion:"5",BatchID:"wrong-version",Payload:raw},
  {SensorID:o.SensorID,Stream:Conntrack,SchemaVersion:"6",BatchID:"wrong-stream",Payload:raw},
  {SensorID:o.SensorID,Stream:Observations,SchemaVersion:"6",BatchID:"mixed",Payload:append(append([]byte{},raw...),[]byte("{"+stamp+`,"schema_version":"5","sensor_id":"sensor-a","observed":{},"context":{},"enrichment":{}}`+"\n")...)},
 }{
  if _,err=s.Preserve(bad);err==nil{t.Fatal("invalid batch admitted",bad.BatchID)}
 }
 entries,err:=os.ReadDir(dir);if err!=nil||len(entries)!=0{t.Fatal("invalid batch published",entries,err)}
 receipt,err:=s.Preserve(b);if err!=nil||receipt.AlreadyPreserved||receipt.RecordCount!=1{t.Fatal(receipt,err)}
 key,err:=ReadyKey(b.SensorID,b.Stream,b.BatchID);if err!=nil{t.Fatal(err)}
 meta,payload,err:=ReadReady(dir,key);if err!=nil||meta.SchemaVersion!="6"||!bytes.Equal(payload,raw){t.Fatal(meta,err)}
 s,err=OpenReadyCustodyV6(dir);if err!=nil{t.Fatal(err)}
 receipt,err=s.Preserve(b);if err!=nil||!receipt.AlreadyPreserved{t.Fatal(receipt,err)}
 o.ObservedAt=o.ObservedAt.Add(time.Nanosecond);changed,err:=v6.Encode(o);if err!=nil{t.Fatal(err)}
 b.Payload=append(changed,'\n')
 if _,err=s.Preserve(b);!errors.Is(err,ErrBatchConflict){t.Fatal("conflict accepted",err)}
 // Historical V5 is still supported by this explicitly enabled receiver.
 old,err:=json.Marshal(o);if err!=nil{t.Fatal(err)}
 b.BatchID="v5-a";b.SchemaVersion="5";b.Payload=append(old,'\n')
 if _,err=s.Preserve(b);err!=nil{t.Fatal(err)}
}
