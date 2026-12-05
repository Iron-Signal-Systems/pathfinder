package bulk

import(
 "bytes"
 "compress/gzip"
 "crypto/sha256"
 "encoding/hex"
 "io"
 "testing"
)
func TestStreamMemberProof(t *testing.T){
 raw:=bytes.Repeat([]byte("{\"x\":\"abcdef\"}\n"),10000)
 base:=desc("stream",raw);base.RecordCount=10000
 var z bytes.Buffer
 g:=gzip.NewWriter(&z);if _,e:=g.Write(raw);e!=nil{t.Fatal(e)};if e:=g.Close();e!=nil{t.Fatal(e)}
 gz:=base;gz.Encoding="gzip";gz.EncodedBytes=z.Len();sum:=sha256.Sum256(z.Bytes());gz.EncodedSHA256=hex.EncodeToString(sum[:])
 for _,v:=range []struct{d Descriptor;b []byte}{{base,raw},{gz,z.Bytes()}}{
  var out bytes.Buffer
  if e:=DecodeMemberTo(v.d,bytes.NewReader(v.b),&out);e!=nil||!bytes.Equal(out.Bytes(),raw){t.Fatal("valid stream",e)}
  if e:=VerifyEncodedStream(v.d,bytes.NewReader(v.b));e!=nil{t.Fatal(e)}
  for _,bad:=range [][]byte{v.b[:len(v.b)-1],append(append([]byte{},v.b...),0)}{
   if e:=DecodeMemberTo(v.d,bytes.NewReader(bad),io.Discard);e==nil{t.Fatal("bad frame admitted")}
  }
  bad:=v.d;bad.RecordCount++
  if e:=DecodeMemberTo(bad,bytes.NewReader(v.b),io.Discard);e==nil{t.Fatal("false count admitted")}
 }
 bad:=gz;bad.PayloadBytes--
 if e:=DecodeMemberTo(bad,bytes.NewReader(z.Bytes()),io.Discard);e==nil{t.Fatal("false decoded bound")}
 bad=gz;bad.PayloadSHA256=hex.EncodeToString(make([]byte,32))
 if e:=DecodeMemberTo(bad,bytes.NewReader(z.Bytes()),io.Discard);e==nil{t.Fatal("false raw digest")}
 corrupt:=append([]byte(nil),z.Bytes()...);corrupt[len(corrupt)-1]^=1
 h:=sha256.Sum256(corrupt);bad=gz;bad.EncodedSHA256=hex.EncodeToString(h[:])
 if e:=DecodeMemberTo(bad,bytes.NewReader(corrupt),io.Discard);e==nil{t.Fatal("bad gzip checksum admitted")}
}
func TestReadMemberStreamsBounds(t *testing.T){
 raw:=[]byte("{}\n");m:=Manifest{Members:[]Descriptor{desc("a",raw),desc("b",raw)}}
 p,e:=BuildPlan(m,MaxWireBytes);if e!=nil{t.Fatal(e)}
 data:=bytes.Repeat(raw,2)
 seen:=0
 if e=ReadMemberStreams(bytes.NewReader(data),p,func(d Descriptor,r io.Reader)error{seen++;return DecodeMemberTo(d,r,io.Discard)});e!=nil||seen!=2{t.Fatal(seen,e)}
 if e=ReadMemberStreams(bytes.NewReader(data),p,func(Descriptor,io.Reader)error{return nil});e==nil{t.Fatal("unconsumed frame")}
 for _,bad:=range [][]byte{data[:len(data)-1],append(append([]byte{},data...),0)}{
  if e=ReadMemberStreams(bytes.NewReader(bad),p,VerifyEncodedStream);e==nil{t.Fatal("invalid framing")}
 }
}
