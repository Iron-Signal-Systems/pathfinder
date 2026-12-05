package bulk
import(
 "bytes"
 "crypto/sha256"
 "encoding/hex"
 "io"
 "testing"
)
func desc(id string,b []byte)Descriptor{
 h:=sha256.Sum256(b);s:=hex.EncodeToString(h[:])
 return Descriptor{SensorID:"Gateway",Stream:"observations",SchemaVersion:"6",BatchID:id,PayloadSHA256:s,PayloadBytes:len(b),RecordCount:1,Encoding:"identity",EncodedSHA256:s,EncodedBytes:len(b)}
}
func TestStreamingRoundTrip(t *testing.T){
 b:=[]byte("{}\n")
 m:=Manifest{Members:[]Descriptor{desc("one",b),desc("two",b)}}
 var out bytes.Buffer
 p,err:=Write(&out,m,MaxWireBytes,func(Descriptor)(io.ReadCloser,error){return io.NopCloser(bytes.NewReader(b)),nil})
 if err!=nil||p.WireBytes!=int64(out.Len()){t.Fatal(p,err)}
 wire:=append([]byte(nil),out.Bytes()...)
 r:=bytes.NewReader(wire)
 got,err:=ReadManifest(r,MaxWireBytes);if err!=nil||got.ID!=p.ID{t.Fatal(got,err)}
 count:=0
 if err=ReadMembers(r,got,func(d Descriptor,v []byte)error{
  if !bytes.Equal(v,b)||d.BatchID!=m.Members[count].BatchID{t.Fatal("member changed")}
  count++;return nil
 });err!=nil||count!=2{t.Fatal(count,err)}
 for _,bad:=range [][]byte{wire[:len(wire)-1],append(append([]byte{},wire...),0)}{
  r=bytes.NewReader(bad)
  got,err=ReadManifest(r,MaxWireBytes);if err!=nil{t.Fatal(err)}
  if ReadMembers(r,got,func(Descriptor,[]byte)error{return nil})==nil{t.Fatal("bad length accepted")}
 }
 wire[len(wire)-1]^=1
 r=bytes.NewReader(wire);got,err=ReadManifest(r,MaxWireBytes);if err!=nil{t.Fatal(err)}
 if ReadMembers(r,got,func(Descriptor,[]byte)error{return nil})==nil{t.Fatal("corruption accepted")}
}
func TestLimitsAndIdentity(t *testing.T){
 b:=[]byte("{}\n");d:=desc("one",b)
 if _,err:=BuildPlan(Manifest{Members:[]Descriptor{d,d}},MaxWireBytes);err==nil{t.Fatal("duplicate accepted")}
 other:=desc("two",b);other.SensorID="Other"
 if _,err:=BuildPlan(Manifest{Members:[]Descriptor{d,other}},MaxWireBytes);err==nil{t.Fatal("mixed sensor accepted")}
 if _,err:=BuildPlan(Manifest{Members:[]Descriptor{d}},12);err==nil{t.Fatal("wire limit ignored")}
 if _,err:=BuildPlan(Manifest{Members:[]Descriptor{d}},MaxWireBytes+1);err==nil{t.Fatal("maximum ignored")}
}
