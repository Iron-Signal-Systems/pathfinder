package sensoringest

import(
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "errors"
 "os"
 "path/filepath"
 "testing"
 "time"

 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
)
func TestReadyStreamChunkBoundaries(t *testing.T){
 o:=v5.New();o.SensorID="sensor-a";o.ObservedAt=time.Unix(1796390400,123).UTC();o.Observed.Network.Protocol="tcp"
 line,err:=v6.Encode(o);if err!=nil{t.Fatal(err)}
 raw:=bytes.Repeat(append(line,'\n'),3)
 for _,chunkSize:=range []int{1,7,len(line),len(line)+1,64<<10}{
  var dst bytes.Buffer
  w:=&readyStreamWriter{ctx:context.Background(),dst:&dst,batch:Batch{SensorID:o.SensorID,Stream:Observations,SchemaVersion:"6"},allowV6:true}
  for pos:=0;pos<len(raw);{
   end:=pos+chunkSize;if end>len(raw){end=len(raw)}
   n,e:=w.Write(raw[pos:end]);if e!=nil||n!=end-pos{t.Fatal(chunkSize,n,e)}
   pos=end
  }
  if w.count!=3||len(w.tail)!=0||!w.first.Equal(o.ObservedAt)||!w.last.Equal(o.ObservedAt)||!bytes.Equal(dst.Bytes(),raw){t.Fatal("changed evidence",chunkSize)}
 }
}
func TestReadyStreamReplayConflict(t *testing.T){
 dir:=filepath.Join(t.TempDir(),"ready")
 if err:=os.Mkdir(dir,0750);err!=nil{t.Fatal(err)}
 if err:=os.Chmod(dir,0750);err!=nil{t.Fatal(err)}
 s,err:=OpenReadyCustodyV6(dir);if err!=nil{t.Fatal(err)}
 o:=v5.New();o.SensorID="sensor-a";o.ObservedAt=time.Unix(1796390400,123).UTC();o.Observed.Network.Protocol="tcp"
 line,err:=v6.Encode(o);if err!=nil{t.Fatal(err)}
 raw:=append(line,'\n');h:=sha256.Sum256(raw);sum:=hex.EncodeToString(h[:])
 d:=bulk.Descriptor{SensorID:o.SensorID,Stream:"observations",SchemaVersion:"6",BatchID:"same",PayloadSHA256:sum,PayloadBytes:len(raw),RecordCount:1,Encoding:"identity",EncodedSHA256:sum,EncodedBytes:len(raw)}
 plan,err:=bulk.BuildPlan(bulk.Manifest{Members:[]bulk.Descriptor{d}},bulk.MaxWireBytes);if err!=nil{t.Fatal(err)}
 for i:=0;i<2;i++{
  got,e:=s.PreserveBulk(context.Background(),bytes.NewReader(raw),plan)
  if e!=nil||len(got)!=1||got[0].AlreadyPreserved!=(i==1){t.Fatal(i,got,e)}
 }
 o.ObservedAt=o.ObservedAt.Add(time.Second)
 other,e:=v6.Encode(o);if e!=nil{t.Fatal(e)};other=append(other,'\n')
 h=sha256.Sum256(other);d.PayloadSHA256=hex.EncodeToString(h[:]);d.EncodedSHA256=d.PayloadSHA256;d.PayloadBytes=len(other);d.EncodedBytes=len(other)
 plan,e=bulk.BuildPlan(bulk.Manifest{Members:[]bulk.Descriptor{d}},bulk.MaxWireBytes);if e!=nil{t.Fatal(e)}
 if got,e:=s.PreserveBulk(context.Background(),bytes.NewReader(other),plan);got!=nil||!errors.Is(e,ErrBatchConflict){t.Fatal(got,e)}
 key,e:=ReadyKey(o.SensorID,Observations,"same");if e!=nil{t.Fatal(e)}
 receipt,got,e:=ReadReady(dir,key);if e!=nil||!bytes.Equal(got,raw){t.Fatal("original lost",e)}
 if !receipt.HasObservedRange()||!receipt.FirstObservedAt.Equal(o.ObservedAt.Add(-time.Second))||!receipt.LastObservedAt.Equal(receipt.FirstObservedAt){t.Fatal("incorrect receipt range",receipt)}
 entries,e:=os.ReadDir(dir);if e!=nil{t.Fatal(e)}
 for _,entry:=range entries{if bytes.HasPrefix([]byte(entry.Name()),[]byte(".pending-")){t.Fatal("temporary file leaked")}}
}
