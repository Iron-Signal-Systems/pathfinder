package bulk

import(
 "bytes"
 "compress/gzip"
 "crypto/sha256"
 "encoding/hex"
 "errors"
 "fmt"
 "io"
)

// ReadMemberStreams supplies a bounded, synchronous reader for each member.
// A visitor must consume exactly its frame. It cannot retain the reader or
// use it asynchronously. Framing alone does not prove member integrity.
func ReadMemberStreams(r io.Reader,p Plan,visit func(Descriptor,io.Reader)error)error{
 if r==nil||visit==nil{return errors.New("bulk: missing reader/visitor")}
 check,err:=BuildPlan(p.Manifest,MaxWireBytes)
 if err!=nil||check.ID!=p.ID||check.WireBytes!=p.WireBytes||check.RawBytes!=p.RawBytes||check.Records!=p.Records{return errors.New("bulk: invalid plan")}
 for _,d:=range check.Manifest.Members{
  frame:=&io.LimitedReader{R:r,N:int64(d.EncodedBytes)}
  if err=visit(d,frame);err!=nil{return err}
  if frame.N!=0{return errors.New("bulk: incomplete member consumption")}
 }
 var extra [1]byte
 if n,e:=io.ReadFull(r,extra[:]);n!=0||e!=io.EOF{return errors.New("bulk: trailing data")}
 return nil
}

// VerifyEncodedStream checks one exact encoded member without retaining it.
// Raw proof is separate. The caller supplies an independently bounded frame.
func VerifyEncodedStream(d Descriptor,r io.Reader)error{
 if r==nil{return errors.New("bulk: missing encoded reader")}
 if err:=d.validate();err!=nil{return err}
 h:=sha256.New()
 n,err:=io.Copy(h,io.LimitReader(r,int64(d.EncodedBytes)+1))
 if err!=nil{return err}
 if n!=int64(d.EncodedBytes)||hex.EncodeToString(h.Sum(nil))!=d.EncodedSHA256{return errors.New("bulk: encoded length or digest mismatch")}
 return nil
}

// DecodeMemberTo proves the exact encoded and decoded lengths, both SHA256
// digests, gzip integrity, original record count and final newline using
// bounded buffers. dst receives provisional bytes: caller MUST discard them
// on failure and MUST NOT publish evidence before this returns success.
// JSON schema/identity validation remains the receiver's responsibility.
func DecodeMemberTo(d Descriptor,r io.Reader,dst io.Writer)error{
 if r==nil||dst==nil{return errors.New("bulk: missing member stream")}
 if err:=d.validate();err!=nil{return err}
 eh,rh:=sha256.New(),sha256.New()
 limited:=&io.LimitedReader{R:r,N:int64(d.EncodedBytes)}
 encoded:=io.TeeReader(limited,eh)
 var raw io.Reader=encoded
 var gz *gzip.Reader
 if d.Encoding=="gzip"{
  var err error
  gz,err=gzip.NewReader(encoded);if err!=nil{return err}
  defer gz.Close()
  raw=gz
 }
 // LimitReader with one extra decoded byte catches a false raw length and
 // forces gzip to verify its terminal checksum for an exactly sized member.
 bounded:=&io.LimitedReader{R:raw,N:int64(d.PayloadBytes)+1}
 proof:=&rawStreamProof{dst:io.MultiWriter(dst,rh),remaining:int64(d.PayloadBytes)}
 if _,err:=io.CopyBuffer(proof,bounded,make([]byte,64<<10));err!=nil{return err}
 if gz!=nil{if err:=gz.Close();err!=nil{return err}}
 if limited.N!=0||hex.EncodeToString(eh.Sum(nil))!=d.EncodedSHA256{return errors.New("bulk: encoded length or digest mismatch")}
 var extra [1]byte
 if n,e:=io.ReadFull(r,extra[:]);n!=0||e!=io.EOF{return errors.New("bulk: encoded trailing bytes")}
 if proof.remaining!=0||proof.last!='\n'||proof.count!=int64(d.RecordCount)||hex.EncodeToString(rh.Sum(nil))!=d.PayloadSHA256{return errors.New("bulk: raw length, digest, count or termination mismatch")}
 return nil
}
type rawStreamProof struct{
 dst io.Writer
 remaining,count int64
 last byte
}
func(w *rawStreamProof) Write(b []byte)(int,error){
 if int64(len(b))>w.remaining{return 0,fmt.Errorf("bulk: decoded byte limit exceeded")}
 n,err:=w.dst.Write(b)
 if n>0{w.remaining-=int64(n);w.count+=int64(bytes.Count(b[:n],[]byte{'\n'}));w.last=b[n-1]}
 if err==nil&&n!=len(b){err=io.ErrShortWrite}
 return n,err
}
