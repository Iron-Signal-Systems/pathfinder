package sensoringest

import(
 "bytes"
 "compress/gzip"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "errors"
 "io"
 "math"
 "testing"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
)
func wirelessDigest(b []byte)string{d:=sha256.Sum256(b);return hex.EncodeToString(d[:])}
func wirelessRaw[T w.Facts](t *testing.T,r w.Record[T])[]byte{
 t.Helper();x,e:=w.Encode(r);if e!=nil{t.Fatal(e)};return append(x,'\n')
}
func wirelessDescriptor(t *testing.T,stream string,raw []byte,compress bool)(bulk.Descriptor,[]byte){
 t.Helper();encoded:=raw;encoding:="identity"
 if compress{var b bytes.Buffer;g:=gzip.NewWriter(&b);if _,e:=g.Write(raw);e!=nil{t.Fatal(e)};if e:=g.Close();e!=nil{t.Fatal(e)};encoded=b.Bytes();encoding="gzip"}
 return bulk.Descriptor{SensorID:"fixture-sensor",Stream:stream,SchemaVersion:"1",BatchID:"fixture-original",PayloadSHA256:wirelessDigest(raw),PayloadBytes:len(raw),RecordCount:bytes.Count(raw,[]byte{'\n'}),Encoding:encoding,EncodedSHA256:wirelessDigest(encoded),EncodedBytes:len(encoded)},encoded
}
func wirelessWiFi()w.WiFiRecord{return w.WiFiRecord{SchemaVersion:1,SensorID:"fixture-sensor",CaptureInstance:"epoch",InterfaceName:"wlan0",CaptureMethod:"passive_frame",TimestampSource:"driver_clock",Kind:"beacon",DecodeState:"complete",WindowSeconds:300,FirstNS:20,LastNS:30,Count:3000}}
func TestWirelessCandidateSharedBulk(t *testing.T){
 x:=wirelessWiFi();a:=wirelessRaw(t,x);x.FirstNS=1;x.LastNS=5;x.Count=2;a=append(a,wirelessRaw(t,x)...)
 c:=w.ClassicRecord{SchemaVersion:1,SensorID:"fixture-sensor",CaptureInstance:"epoch",InterfaceName:"hci0",CaptureMethod:"active_discovery",TimestampSource:"api_report",Kind:"inquiry_result",DecodeState:"complete",WindowSeconds:300,FirstNS:7,LastNS:8,Count:4}
 l:=w.LERecord{SchemaVersion:1,SensorID:"fixture-sensor",CaptureInstance:"epoch",InterfaceName:"hci0",CaptureMethod:"passive_report",TimestampSource:"api_report",Kind:"advertisement",DecodeState:"complete",WindowSeconds:300,FirstNS:9,LastNS:10,Count:5}
 raws:=[][]byte{a,wirelessRaw(t,c),wirelessRaw(t,l)}
 streams:=[]string{"wifi","bluetooth_classic","bluetooth_le"}
 wants:=[]WirelessSummary{{2,3002,1,30},{1,4,7,8},{1,5,9,10}}
 for _,compress:=range []bool{false,true}{
  var m bulk.Manifest;encoded:=map[string][]byte{}
  for i,s:=range streams{d,p:=wirelessDescriptor(t,s,raws[i],compress);m.Members=append(m.Members,d);encoded[s]=p}
  var wire bytes.Buffer
  plan,e:=bulk.Write(&wire,m,bulk.MaxWireBytes,func(d bulk.Descriptor)(io.ReadCloser,error){return io.NopCloser(bytes.NewReader(encoded[d.Stream])),nil});if e!=nil{t.Fatal(e)}
  got,e:=bulk.ReadManifest(&wire,bulk.MaxWireBytes);if e!=nil||got.ID!=plan.ID{t.Fatal(e)}
  i:=0
  e=bulk.ReadMemberStreams(&wire,got,func(d bulk.Descriptor,r io.Reader)error{
   s,e:=ValidateWirelessCandidateMember(context.Background(),d,r,"fixture-sensor");if e!=nil{return e}
   if s!=wants[i]{t.Fatalf("summary %d: %+v",i,s)}
   i++;return nil
  });if e!=nil||i!=3{t.Fatal(i,e)}
  // Framing recognition must not enable direct READY admission.
  store:=&ReadyCustody{}
  if _,e=store.PreserveBulk(context.Background(),bytes.NewReader(nil),got);!errors.Is(e,ErrUnsupported){t.Fatal("wireless READY not fenced",e)}
 }
}
func TestWirelessCandidateRejects(t *testing.T){
 x:=wirelessWiFi();raw:=wirelessRaw(t,x)
 for _,test:=range []struct{name,stream string;raw []byte}{
  {"wrong stream","bluetooth_le",raw},
  {"CRLF","wifi",append(append([]byte{},raw[:len(raw)-1]...), '\r','\n')},
  {"noncanonical","wifi",append([]byte{' '},raw...)},
 }{
  t.Run(test.name,func(t *testing.T){d,p:=wirelessDescriptor(t,test.stream,test.raw,false);s,e:=ValidateWirelessCandidateMember(context.Background(),d,bytes.NewReader(p),"fixture-sensor");if e==nil||s!=(WirelessSummary{}){t.Fatal("accepted invalid member",s,e)}})
 }
 d,p:=wirelessDescriptor(t,"wifi",raw,true)
 bad:=append([]byte{},p...);bad[len(bad)-1]^=1
 if s,e:=ValidateWirelessCandidateMember(context.Background(),d,bytes.NewReader(bad),"fixture-sensor");e==nil||s!=(WirelessSummary{}){t.Fatal("accepted corrupt gzip")}
 if _,e:=ValidateWirelessCandidateMember(context.Background(),d,bytes.NewReader(p),"other");!errors.Is(e,ErrSensorMismatch){t.Fatal(e)}
 d.SchemaVersion="2";if _,e:=ValidateWirelessCandidateMember(context.Background(),d,bytes.NewReader(p),"fixture-sensor");!errors.Is(e,ErrUnsupported){t.Fatal(e)}
 x.Count=math.MaxInt64;a:=wirelessRaw(t,x);x.Count=1;a=append(a,wirelessRaw(t,x)...)
 d,p=wirelessDescriptor(t,"wifi",a,false)
 if s,e:=ValidateWirelessCandidateMember(context.Background(),d,bytes.NewReader(p),"fixture-sensor");e==nil||s!=(WirelessSummary{}){t.Fatal("accepted overflow")}
}
