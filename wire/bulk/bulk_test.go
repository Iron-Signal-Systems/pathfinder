package bulk
import(
 "bytes"
 "compress/gzip"
 "fmt"
 "time"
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

// Exercise near-ceiling compressed framing with bounded streaming, without
// allocating a complete 256 MiB container. NoCompression makes the gzip
// fixture large reproducibly; this is a wire test, not a sensor benchmark.
func TestNear256MiBStreaming(t *testing.T){
 const testWireLimit int64=256<<20
 raw:=bytes.Repeat([]byte("{\"fixture\":\""+string(bytes.Repeat([]byte("x"),1000))+"\"}\n"),8200)
 if len(raw)>MaxMemberBytes{t.Fatal("fixture too large")}
 var compressed bytes.Buffer
 gz,err:=gzip.NewWriterLevel(&compressed,gzip.NoCompression);if err!=nil{t.Fatal(err)}
 if _,err=gz.Write(raw);err!=nil{t.Fatal(err)}
 if err=gz.Close();err!=nil{t.Fatal(err)}
 encoded:=compressed.Bytes()
 base:=desc("fixture",raw)
 base.RecordCount=8200;base.Encoding="gzip";base.EncodedBytes=len(encoded)
 h:=sha256.Sum256(encoded);base.EncodedSHA256=hex.EncodeToString(h[:])
 m:=Manifest{}
 for i:=0;i<64;i++{
  d:=base;d.BatchID=fmt.Sprintf("near-limit-%03d",i)
  candidate:=Manifest{Members:append(append([]Descriptor(nil),m.Members...),d)}
  if _,err=BuildPlan(candidate,testWireLimit);err!=nil{break}
  m=candidate
 }
 plan,err:=BuildPlan(m,testWireLimit)
 if err!=nil||plan.WireBytes<testWireLimit-(8<<20){t.Fatal(plan.WireBytes,err)}
 if _,err=BuildPlan(m,plan.WireBytes-1);err==nil{t.Fatal("one-byte overflow accepted")}
 pr,pw:=io.Pipe()
 done:=make(chan error,1)
 started:=time.Now()
 go func(){
  _,e:=Write(pw,m,testWireLimit,func(Descriptor)(io.ReadCloser,error){return io.NopCloser(bytes.NewReader(encoded)),nil})
  _=pw.CloseWithError(e);done<-e
 }()
 defer pr.Close()
 got,err:=ReadManifest(pr,testWireLimit);if err!=nil{t.Fatal(err)}
 if got.ID!=plan.ID||got.WireBytes!=plan.WireBytes{t.Fatal("manifest changed")}
 n:=0
 err=ReadMembers(pr,got,func(d Descriptor,b []byte)error{
  original,e:=DecodeMember(d,b);if e!=nil{return e}
  if !bytes.Equal(original,raw){return fmt.Errorf("decoded fixture mismatch")}
  n++;return nil
 })
 if err!=nil{t.Fatal(err)}
 if err=<-done;err!=nil{t.Fatal(err)}
 if n!=len(m.Members){t.Fatal("missing member")}
 t.Logf("BULK_NEAR_256_MIB_PASS wire_bytes=%d members=%d records=%d seconds=%.3f",plan.WireBytes,n,plan.Records,time.Since(started).Seconds())
}

func TestFrameDecodeAndOriginalVerificationBoundaries(t *testing.T){
 raw:=[]byte("{}\n")
 d:=desc("split",raw)
 var gzbuf bytes.Buffer
 gz:=gzip.NewWriter(&gzbuf)
 if _,err:=gz.Write(raw);err!=nil{t.Fatal(err)}
 if err:=gz.Close();err!=nil{t.Fatal(err)}
 encoded:=gzbuf.Bytes()
 h:=sha256.Sum256(encoded)
 d.Encoding="gzip";d.EncodedSHA256=hex.EncodeToString(h[:]);d.EncodedBytes=len(encoded)
 got,err:=DecodeMemberPayload(d,encoded)
 if err!=nil||!bytes.Equal(got,raw){t.Fatal(err)}
 bad:=d;bad.PayloadSHA256=hex.EncodeToString(make([]byte,32))
 if _,err=DecodeMemberPayload(bad,encoded);err!=nil{t.Fatal("partial decode unexpectedly checked original hash",err)}
 if _,err=DecodeMember(bad,encoded);err==nil{t.Fatal("full decode accepted false original digest")}
 bad=d;bad.RecordCount=2
 if _,err=DecodeMember(bad,encoded);err==nil{t.Fatal("full decode accepted false count")}
 corrupt:=append([]byte(nil),encoded...);corrupt[len(corrupt)-1]^=1
 if _,err=DecodeMemberPayload(d,corrupt);err==nil{t.Fatal("encoded corruption accepted")}
 h=sha256.Sum256(corrupt);bad=d;bad.EncodedSHA256=hex.EncodeToString(h[:])
 if _,err=DecodeMemberPayload(bad,corrupt);err==nil{t.Fatal("gzip checksum corruption accepted with matching encoded hash")}
 p,err:=BuildPlan(Manifest{Members:[]Descriptor{d}},MaxWireBytes);if err!=nil{t.Fatal(err)}
 if err=ReadMemberFrames(bytes.NewReader(corrupt),p,func(d Descriptor,b []byte)error{
  _,e:=DecodeMemberPayload(d,b);return e
 });err==nil{t.Fatal("worker accepted corrupt frame")}
}

// Verify the actual 4 GiB envelope boundary with descriptor arithmetic,
// without a 4 GiB memory allocation or artificial multi-GiB CI disk I/O.
// The unchanged 256 MiB streaming test exercises physical frame transfer.
func TestFourGiBWireBoundary(t *testing.T){
 const ceiling int64=4<<30
 if MaxWireBytes!=ceiling{t.Fatal(MaxWireBytes)}
 base:=desc("fixture",[]byte("{}\n"))
 base.PayloadBytes=MaxBufferedMemberBytes;base.EncodedBytes=MaxBufferedMemberBytes
 m:=Manifest{}
 for i:=0;i<511;i++{
  d:=base;d.BatchID=fmt.Sprintf("large-%04d",i);m.Members=append(m.Members,d)
 }
 p,err:=BuildPlan(m,ceiling);if err!=nil{t.Fatal(err)}
 last:=base;last.BatchID="last"
 // Find the exact largest legal final member, including manifest bytes.
 low,high:=1,MaxBufferedMemberBytes
 for low<high{
  mid:=low+(high-low+1)/2
  last.PayloadBytes=mid;last.EncodedBytes=mid
  candidate:=Manifest{Members:append(append([]Descriptor(nil),m.Members...),last)}
  if _,e:=BuildPlan(candidate,ceiling);e==nil{low=mid}else{high=mid-1}
 }
 last.PayloadBytes=low;last.EncodedBytes=low
 m.Members=append(m.Members,last)
 p,err=BuildPlan(m,ceiling);if err!=nil||p.WireBytes<ceiling-1||p.WireBytes>ceiling{t.Fatal(p.WireBytes,err)}
 var header bytes.Buffer
 got,err:=WriteHeader(&header,m,ceiling);if err!=nil||got.ID!=p.ID{t.Fatal(err)}
 recovered,err:=ReadManifest(&header,ceiling);if err!=nil||recovered.WireBytes!=p.WireBytes||recovered.ID!=p.ID{t.Fatal(recovered.WireBytes,err)}
 if _,err=BuildPlan(m,p.WireBytes-1);err==nil{t.Fatal("configured ceiling ignored")}
 m.Members[len(m.Members)-1].EncodedBytes+=2;m.Members[len(m.Members)-1].PayloadBytes+=2
 if _,err=BuildPlan(m,ceiling);err==nil{t.Fatal("4 GiB overflow accepted")}
}
