//go:build freebsd || linux

package custody

import (
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "os"
 "path/filepath"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/archivecodec"
)

const ProofFormat = "pathfinder-cold-readback-v2"
const ProofSuffix = ".archive-verified.json"

// Proof is deterministic for an exact original and immutable manifest.
// Authority comes from the verifier-only writable proof root, not from
// the digest alone. This is not B proof or receiver retirement authority.
type Proof struct {
 Format string `json:"format"`
 Key string `json:"key"`
 ReceiptSHA256 string `json:"receipt_sha256"`
 ManifestSHA256 string `json:"manifest_sha256"`
 OriginalSHA256 string `json:"original_sha256"`
 OriginalBytes int64 `json:"original_bytes"`
 Records int64 `json:"records"`
 EncodedSHA256 string `json:"encoded_sha256"`
 EncodedBytes int64 `json:"encoded_bytes"`
 MembershipSHA256 string `json:"membership_sha256"`
}

type VerifierConfig struct {
 ArchiveRoot string
 ReadyRoot string
 ProofRoot string
 ZstdPath string
}

type Verifier struct { cfg VerifierConfig }

// OpenVerifier does not open the writer lock or write the archive or READY.
// Deployment must enforce separate service identities and read-only mounts.
// The verifier may only write its separately provisioned proof root.
func OpenVerifier(cfg VerifierConfig)(*Verifier,error){
 if cfg.ZstdPath==""{cfg.ZstdPath="/usr/bin/zstd"}
 if !filepath.IsAbs(cfg.ZstdPath)||filepath.Clean(cfg.ZstdPath)!=cfg.ZstdPath{return nil,ErrConflict}
 for _,p:=range []string{cfg.ArchiveRoot,cfg.ReadyRoot,cfg.ProofRoot}{
  if e:=canonicalDir(p,0750);e!=nil{return nil,e}
 }
 if sameOrNested(cfg.ArchiveRoot,cfg.ReadyRoot)||sameOrNested(cfg.ArchiveRoot,cfg.ProofRoot)||sameOrNested(cfg.ReadyRoot,cfg.ProofRoot){return nil,ErrConflict}
 return &Verifier{cfg:cfg},nil
}

func sha(b []byte)string{
 h:=sha256.Sum256(b)
 return hex.EncodeToString(h[:])
}

// Independently validate the original wire record semantics while decoding.
// A single bounded incomplete record is retained, not the original batch.
type wireCheck struct {
 ctx context.Context
 receipt sensoringest.ReadyReceipt
 tail []byte
 count int
 first,last time.Time
 hours map[int64]int64
}
func(w *wireCheck) line(b []byte)error{
 if e:=w.ctx.Err();e!=nil{return e}
 if len(b)>0&&b[len(b)-1]=='\r'{b=b[:len(b)-1]}
 if len(b)==0||len(b)>sensoringest.MaxRecordBytes||w.count>=w.receipt.RecordCount{return ErrConflict}
 var rec sensoringest.Record
 var e error
 if w.receipt.Stream==sensoringest.Observations&&w.receipt.SchemaVersion=="6"{
  rec,e=sensoringest.ValidateV6Observation(b,w.receipt.SensorID)
 }else{
  rec,e=sensoringest.Validate(w.receipt.Stream,b,w.receipt.SensorID)
 }
 if e!=nil{return fmt.Errorf("archive: original record %d: %w",w.count+1,e)}
 if rec.SchemaVersion!=w.receipt.SchemaVersion||rec.ObservedAt.IsZero(){return ErrConflict}
 at:=rec.ObservedAt.UTC()
 if w.count==0||at.Before(w.first){w.first=at}
 if w.count==0||at.After(w.last){w.last=at}
 if w.hours==nil{w.hours=make(map[int64]int64)}
 hour:=at.Truncate(time.Hour)
 if hour.Year()<1||hour.Year()>9999{return ErrConflict}
 w.hours[hour.Unix()]++
 w.count++
 return nil
}
func(w *wireCheck)Write(p []byte)(int,error){
 rest:=p
 for len(rest)>0{
  line,remaining,found:=bytes.Cut(rest,[]byte{'\n'})
  if len(line)>sensoringest.MaxRecordBytes+1-len(w.tail){return 0,ErrConflict}
  if !found{w.tail=append(w.tail,line...);break}
  if len(w.tail)>0{
   w.tail=append(w.tail,line...)
   if e:=w.line(w.tail);e!=nil{return 0,e}
   w.tail=w.tail[:0]
  }else if e:=w.line(line);e!=nil{return 0,e}
  rest=remaining
 }
 return len(p),nil
}
func(w *wireCheck) finish()error{
 if e:=w.ctx.Err();e!=nil{return e}
 if len(w.tail)!=0||w.count!=w.receipt.RecordCount{return ErrConflict}
 if w.receipt.HasObservedRange()&&(!w.first.Equal(w.receipt.FirstObservedAt)||!w.last.Equal(w.receipt.LastObservedAt)){return ErrConflict}
 return nil
}

func canonicalManifest(dir,key string)(Manifest,[]byte,error){
 m,e:=readManifest(dir,key);if e!=nil{return m,nil,e}
 f,e:=openImmutable(filepath.Join(dir,manifestName),maxManifestBytes);if e!=nil{return m,nil,e};defer f.Close()
 b,e:=io.ReadAll(io.LimitReader(f,maxManifestBytes+1));if e!=nil{return m,nil,e}
 want,e:=json.Marshal(m);if e!=nil{return m,nil,e}
 if !bytes.Equal(b,want){return m,nil,ErrConflict}
 return m,b,nil
}
func publishProof(root,key string,p Proof)error{
 b,e:=json.Marshal(p);if e!=nil{return e}
 return publishVerifierObject(root,key+ProofSuffix,b,maxManifestBytes)
}

func publishVerifierObject(root,name string,b []byte,limit int64)error{
 if len(b)==0||int64(len(b))>limit{return ErrConflict}
 path:=filepath.Join(root,name)
 f,e:=os.CreateTemp(root,".pending-proof-");if e!=nil{return e}
 defer os.Remove(f.Name());defer f.Close()
 if e=f.Chmod(0440);e!=nil{return e}
 if _,e=f.Write(b);e!=nil{return e}
 if e=f.Sync();e!=nil{return e}
 if e=f.Close();e!=nil{return e}
 if e=os.Link(f.Name(),path);e!=nil{
  if !errors.Is(e,os.ErrExist){return e}
  prior,x:=openImmutable(path,limit);if x!=nil{return x}
  actual,x:=io.ReadAll(io.LimitReader(prior,limit+1));prior.Close()
  if x!=nil{return x}
  if !bytes.Equal(actual,b){return ErrConflict}
 }
 if e=syncDir(root);e!=nil{return e}
 return nil
}

// Verify consumes a writer publication only after the writer's successful
// directory durability barriers. expectedManifestSHA must be supplied by
// the future durable writer completion feed (not derived from untrusted
// archive discovery). READY is independently pinned from receiver custody.
// A future retirement gate must establish both durable publication and this
// proof; this library does not implement that gate or its scheduling.
func(v *Verifier) Verify(ctx context.Context,key,expectedManifestSHA string)(Proof,error){
 var zero Proof
 if v==nil||ctx==nil||!validKey(key)||!validKey(expectedManifestSHA){return zero,ErrConflict}
 if e:=ctx.Err();e!=nil{return zero,e}
 receipt,e:=sensoringest.ReadReadyReceipt(v.cfg.ReadyRoot,key);if e!=nil{return zero,e}
 if e=validateReceipt(key,receipt);e!=nil{return zero,e}
 receiptSHA,e:=receiptDigest(receipt);if e!=nil{return zero,e}
 dir:=filepath.Join(v.cfg.ArchiveRoot,key[:2],key)
 m,raw,e:=canonicalManifest(dir,key);if e!=nil{return zero,e}
 manifestSHA:=sha(raw)
 if manifestSHA!=expectedManifestSHA||m.ReceiptSHA256!=receiptSHA{return zero,ErrConflict}
 encoded,e:=openImmutable(filepath.Join(dir,payloadName),m.EncodedBytes);if e!=nil{return zero,e};defer encoded.Close()
 w:=&wireCheck{ctx:ctx,receipt:receipt}
 if e=archivecodec.Verify(ctx,v.cfg.ZstdPath,encoded,w,rawProof(receipt),archivecodec.EncodedProof{Bytes:m.EncodedBytes,SHA256:m.EncodedSHA256});e!=nil{return zero,e}
 if e=w.finish();e!=nil{return zero,e}
 // Recheck the manifest and receipt identities before issuing proof.
 _,again,e:=canonicalManifest(dir,key);if e!=nil{return zero,e}
 if !bytes.Equal(raw,again){return zero,ErrConflict}
 current,e:=sensoringest.ReadReadyReceipt(v.cfg.ReadyRoot,key);if e!=nil{return zero,e}
 currentSHA,e:=receiptDigest(current);if e!=nil{return zero,e}
 if currentSHA!=receiptSHA{return zero,ErrConflict}
 membership,e:=w.membership();if e!=nil{return zero,e}
 p:=Proof{Format:ProofFormat,Key:key,ReceiptSHA256:receiptSHA,ManifestSHA256:manifestSHA,OriginalSHA256:receipt.SHA256,OriginalBytes:int64(receipt.PayloadBytes),Records:int64(receipt.RecordCount),EncodedSHA256:m.EncodedSHA256,EncodedBytes:m.EncodedBytes,MembershipSHA256:sha(membership)}
 if e=ctx.Err();e!=nil{return zero,e}
 if e=publishVerifierObject(v.cfg.ProofRoot,key+MembershipSuffix,membership,MaxMembershipBytes);e!=nil{return zero,e}
 if e=ctx.Err();e!=nil{return zero,e}
 if e=publishProof(v.cfg.ProofRoot,key,p);e!=nil{return zero,e}
 return p,nil
}

// ManifestDigest supplies the canonical manifest identity after a successful
// Archive call. It does not itself establish durable publication.
func ManifestDigest(m Manifest)(string,error){
 if e:=m.validate(m.Key);e!=nil{return "",e}
 b,e:=json.Marshal(m);if e!=nil{return "",e}
 return sha(b),nil
}
