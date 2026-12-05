package sensoringest

import(
 "bytes"
 "context"
 "compress/gzip"
 "crypto/sha256"
 "encoding/hex"
 "errors"
 "fmt"
 "io"
 "os"
 "path/filepath"
 "sync"
 "testing"
 "time"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
)

// Exercise the real READY boundary with multiple in-flight members and
// deliberately reordered preparation. A test gate guarantees that at
// least two slots are admitted before the first is allowed to complete.
type testBulkAdmission struct{
 slots chan struct{}
 firstTwo chan struct{}
 mu sync.Mutex
 active,peak,entered int
}
func(a *testBulkAdmission) AcquireBulkMember(ctx context.Context)error{
 select{case <-ctx.Done():return ctx.Err();case a.slots<-struct{}{}:}
 a.mu.Lock()
 a.active++;a.entered++
 if a.active>a.peak{a.peak=a.active}
 if a.entered==2{close(a.firstTwo)}
 a.mu.Unlock()
 return nil
}
func(a *testBulkAdmission) ReleaseBulkMember(n int64){
 // Holding the first completion permits a second member to be admitted.
 <-a.firstTwo
 a.mu.Lock();a.active--;a.mu.Unlock()
 <-a.slots
}
func TestScheduledBulkReadyReplayAndInvalidTail(t *testing.T){
 dir:=filepath.Join(t.TempDir(),"ready")
 if err:=os.Mkdir(dir,0750);err!=nil{t.Fatal(err)}
 if err:=os.Chmod(dir,0750);err!=nil{t.Fatal(err)}
 s,err:=OpenReadyCustodyV6(dir);if err!=nil{t.Fatal(err)}
 o:=v5.New();o.SensorID="sensor-a";o.ObservedAt=time.Unix(1796390400,123456789).UTC();o.Observed.Network.Protocol="tcp"
 raw,err:=v6.Encode(o);if err!=nil{t.Fatal(err)};raw=append(raw,'\n')
 hash:=sha256.Sum256(raw);digest:=hex.EncodeToString(hash[:])
 manifest:=bulk.Manifest{}
 for i:=0;i<65;i++{
  manifest.Members=append(manifest.Members,bulk.Descriptor{
   SensorID:o.SensorID,Stream:"observations",SchemaVersion:"6",BatchID:fmt.Sprintf("scheduled-%03d",i),
   PayloadSHA256:digest,PayloadBytes:len(raw),RecordCount:1,Encoding:"identity",EncodedSHA256:digest,EncodedBytes:len(raw),
  })
 }
 var buf bytes.Buffer
 p,err:=bulk.Write(&buf,manifest,bulk.MaxWireBytes,func(bulk.Descriptor)(io.ReadCloser,error){return io.NopCloser(bytes.NewReader(raw)),nil})
 if err!=nil{t.Fatal(err)}
 body:=buf.Bytes()
 run:=func(data []byte)([]CustodyReceipt,error){
  r:=bytes.NewReader(data)
  plan,e:=bulk.ReadManifest(r,bulk.MaxWireBytes);if e!=nil{return nil,e}
  a:=&testBulkAdmission{slots:make(chan struct{},4),firstTwo:make(chan struct{})}
  ctx,cancel:=context.WithTimeout(context.Background(),10*time.Second);defer cancel()
  receipts,e:=s.PreserveBulkScheduled(ctx,r,plan,a)
  a.mu.Lock();defer a.mu.Unlock()
  if a.active!=0||a.peak<2||a.peak>4{t.Fatal("admission leak/cap",a.active,a.peak)}
  return receipts,e
 }
 bad:=append(append([]byte(nil),body...),0)
 if receipts,e:=run(bad);e==nil||receipts!=nil{t.Fatal("trailing data accepted",e)}
 receipts,err:=run(body)
 if err!=nil||len(receipts)!=len(p.Manifest.Members){t.Fatal(len(receipts),err)}
 for i,d:=range manifest.Members{
  r:=receipts[i]
  if r.BatchID!=d.BatchID||r.SHA256!=digest||r.RecordCount!=1{t.Fatal("receipt order or identity",i,r)}
  key,e:=ReadyKey(d.SensorID,Observations,d.BatchID);if e!=nil{t.Fatal(e)}
  _,actual,e:=ReadReady(dir,key);if e!=nil||!bytes.Equal(actual,raw){t.Fatal("READY evidence",i,e)}
 }
 receipts,err=run(body);if err!=nil{t.Fatal(err)}
 for _,r:=range receipts{if !r.AlreadyPreserved{t.Fatal("replay not recognized",r)}}
 canceled,cancel:=context.WithCancel(context.Background());cancel()
 reader:=bytes.NewReader(body);plan,e:=bulk.ReadManifest(reader,bulk.MaxWireBytes);if e!=nil{t.Fatal(e)}
 a:=&testBulkAdmission{slots:make(chan struct{},4),firstTwo:make(chan struct{})}
 if r,e:=s.PreserveBulkScheduled(canceled,reader,plan,a);r!=nil||!errors.Is(e,context.Canceled){t.Fatal("cancellation",r,e)}
}

func TestScheduledBulkRejectsFalseOriginalPinsBeforeCustody(t *testing.T){
 dir:=filepath.Join(t.TempDir(),"ready")
 if err:=os.Mkdir(dir,0750);err!=nil{t.Fatal(err)}
 if err:=os.Chmod(dir,0750);err!=nil{t.Fatal(err)}
 s,err:=OpenReadyCustodyV6(dir);if err!=nil{t.Fatal(err)}
 o:=v5.New();o.SensorID="sensor-a";o.ObservedAt=time.Unix(1796390400,123456789).UTC();o.Observed.Network.Protocol="tcp"
 raw,err:=v6.Encode(o);if err!=nil{t.Fatal(err)};raw=append(raw,'\n')
 var gzbuf bytes.Buffer
 gz:=gzip.NewWriter(&gzbuf)
 if _,err=gz.Write(raw);err!=nil{t.Fatal(err)}
 if err=gz.Close();err!=nil{t.Fatal(err)}
 encoded:=gzbuf.Bytes()
 rh,eh:=sha256.Sum256(raw),sha256.Sum256(encoded)
 d:=bulk.Descriptor{SensorID:o.SensorID,Stream:"observations",SchemaVersion:"6",BatchID:"false-original",
  PayloadSHA256:hex.EncodeToString(rh[:]),PayloadBytes:len(raw),RecordCount:1,Encoding:"gzip",EncodedSHA256:hex.EncodeToString(eh[:]),EncodedBytes:len(encoded)}
 for _,which:=range []string{"digest","count","sensor"}{
  bad:=d
  switch which{
  case "digest":bad.PayloadSHA256=hex.EncodeToString(make([]byte,32))
  case "count":bad.RecordCount=2
  case "sensor":bad.SensorID="different"
  }
  p,e:=bulk.BuildPlan(bulk.Manifest{Members:[]bulk.Descriptor{bad}},bulk.MaxWireBytes);if e!=nil{t.Fatal(e)}
  a:=&testBulkAdmission{slots:make(chan struct{},4),firstTwo:make(chan struct{}),entered:2}
  close(a.firstTwo)
  got,e:=s.PreserveBulkScheduled(context.Background(),bytes.NewReader(encoded),p,a)
  if e==nil||got!=nil{t.Fatal("false original admitted",which,e)}
  entries,e:=os.ReadDir(dir);if e!=nil||len(entries)!=0{t.Fatal("invalid evidence reached custody",which,entries,e)}
  a.mu.Lock();active:=a.active;a.mu.Unlock()
  if active!=0{t.Fatal("leaked worker",active)}
 }
}
