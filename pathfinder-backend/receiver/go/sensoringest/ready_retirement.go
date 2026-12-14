package sensoringest

// The receiver alone owns deletion. A durable proof from the separately
// provisioned B-only writable directory authorizes retiring exact custody.
// The receipt (not the payload) is retained out of the READY namespace
// for lost-ACK replay and crash recovery.
import(
 "bytes"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "os"
 "path/filepath"
 "strings"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
)
const RetiredDirectory="retired"
const VerifiedSuffix=".verified"
func validRetirementKey(key string)bool{
 b,e:=hex.DecodeString(key);return e==nil&&len(b)==sha256.Size&&hex.EncodeToString(b)==key
}
func VerificationProof(r ReadyReceipt)([]byte,error){
 b,e:=json.Marshal(r);if e!=nil{return nil,e}
 h:=sha256.Sum256(append([]byte("pathfinder-relational-b-verified-v1\x00"),b...))
 return []byte(hex.EncodeToString(h[:])+"\n"),nil
}
func ReadRetiredReceipt(directory,key string)(ReadyReceipt,error){
 if !validRetirementKey(key){return ReadyReceipt{},ErrInvalidBatch}
 return readReceiptAt(filepath.Join(directory,RetiredDirectory,key+".receipt.json"),key)
}
// RetiredComplete is safe to use for stale discovery and checkpoint
// cleanup only after the receiver's durable receipt is visible and all
// temporary names have been removed.
func RetiredComplete(directory,key string)(bool,error){
 r,e:=ReadRetiredReceipt(directory,key);if e!=nil{
  if errors.Is(e,os.ErrNotExist){return false,nil};return false,e
 }
 expired,e:=ReadExpiredDisposition(directory,key,r);if e!=nil{return false,e}
 _,mixed,e:=ReadMixedDisposition(directory,key,r);if e!=nil{return false,e}
 if expired&&mixed{return false,ErrCustodyCorrupt}
 for _,suffix:=range []string{".ready.json",".ndjson",".receipt.json"}{
  if _,e:=os.Lstat(filepath.Join(directory,key+suffix));e==nil{return false,nil}else if !errors.Is(e,os.ErrNotExist){return false,e}
 }
 // An authorization without a post-unlink completion marker is still
 // pending, even when the temporary names are already absent.
 if _,e:=os.Lstat(filepath.Join(directory,RetiredDirectory,key+TieredAuthorizationSuffix));e==nil{
  _,complete,e:=ReadTieredCleanupPins(directory,key)
  return complete,e
 }else if !errors.Is(e,os.ErrNotExist){return false,e}
 return true,nil
}
// EnableRetirement runs before HTTP admission. The dedicated receipt
// directory is receiver-owned and read-only to A/B. The caller provisions
// the B-owned proof root separately; the receiver sees it read-only.
func(s *ReadyCustody)EnableRetirement()error{
 if s==nil{return ErrInvalidBatch}
 if _,e:=os.Lstat(filepath.Join(s.directory,SoRPolicyFile));e==nil{return fmt.Errorf("explicit SoR retirement policy required")}else if !errors.Is(e,os.ErrNotExist){return e}
 if _,e:=os.Lstat(filepath.Join(s.directory,TieredPolicyFile));e==nil{return fmt.Errorf("tiered retirement policy already enabled")}else if !errors.Is(e,os.ErrNotExist){return e}
 return s.enableRetirement()
}
func(s *ReadyCustody)enableRetirement()error{
 root:=filepath.Join(s.directory,RetiredDirectory)
 if e:=os.Mkdir(root,0750);e!=nil&&!errors.Is(e,os.ErrExist){return e}
 i,e:=os.Lstat(root);if e!=nil{return e}
 if !i.IsDir()||i.Mode().Perm()!=0750{return ErrCustodyCorrupt}
 if e=syncDirectory(s.directory);e!=nil{return e}
 s.retirement=true
 return s.RecoverRetired()
}
// RetireVerified never blocks active transfers waiting for a write lock.
// A later pass retries when the receiver is idle. Holding this lock across
// a single retirement fences all single/bulk prepare and publication paths.
func(s *ReadyCustody)RetireVerified(key string,proof []byte)(bool,error){
 return s.retireWithProof(key,proof,VerifiedSuffix)
}
func(s *ReadyCustody)retireWithProof(key string,proof []byte,kind string)(bool,error){
 if s==nil||!s.retirement||!validRetirementKey(key)||(kind!=MixedSuffix&&len(proof)!=65)||(kind==MixedSuffix&&(len(proof)==0||len(proof)>4096)){return false,ErrInvalidBatch}
 if !s.retireMu.TryLock(){return false,nil}
 defer s.retireMu.Unlock()
 r,e:=ReadRetiredReceipt(s.directory,key)
 retired:=e==nil
 if errors.Is(e,os.ErrNotExist){r,e=ReadReadyReceipt(s.directory,key)}
 if e!=nil{return false,e}
 wireless:=bulk.IsWirelessStream(string(r.Stream))
 if wireless&&!s.wirelessCandidate&&!s.wirelessAdmission||!wireless&&s.wirelessCandidate{return false,ErrUnsupported}
 if wireless&&s.tiered!=nil{return false,ErrUnsupported}
 if s.wirelessCandidate&&(kind!=VerifiedSuffix||s.tiered!=nil){return false,ErrUnsupported}
 want,e:=VerificationProof(r);if e!=nil{return false,e}
 if kind==ExpiredSuffix||kind==MixedSuffix{
  if s.tiered!=nil{return false,ErrInvalidBatch}
  if _,e=os.Stat(filepath.Join(s.directory,SoRPolicyFile));e!=nil{return false,e}
  if kind==ExpiredSuffix{want,e=ExpirationProof(r);if e!=nil{return false,e}}else{if _,e=parseMixedDisposition(proof,r);e!=nil{return false,e};want=proof}
 }else if kind!=VerifiedSuffix{return false,ErrInvalidBatch}
 if !bytes.Equal(proof,want){return false,fmt.Errorf("%w: B proof differs from exact custody receipt",ErrCustodyCorrupt)}
 if s.correlation!=nil{
  if kind!=VerifiedSuffix{return false,ErrUnsupported}
  ok,x:=s.requireCorrelationCommit(key,r,want,retired)
  if x!=nil||!ok{return false,x}
 }
 if s.tiered!=nil{
  pending,x:=s.hasTieredRecovery(key,r);if x!=nil{return false,x}
  if pending&&!retired{return false,ErrCustodyCorrupt}
  if !pending{
   if e=s.requireTieredProofs(key,r,want);errors.Is(e,os.ErrNotExist){return false,nil}else if e!=nil{return false,e}
  }
 }
 root:=filepath.Join(s.directory,RetiredDirectory)
 dest:=filepath.Join(root,key+".receipt.json")
 // Publish the distinct disposition before a replay tombstone. A crash
 // before the tombstone leaves READY intact and requires the B proof again.
 expired,e:=ReadExpiredDisposition(s.directory,key,r);if e!=nil{return false,e}
 _,mixed,e:=ReadMixedDisposition(s.directory,key,r);if e!=nil{return false,e}
 if (expired&&kind!=ExpiredSuffix)||(mixed&&kind!=MixedSuffix){return false,ErrCustodyCorrupt}
 switch kind{
 case ExpiredSuffix:
  if retired&&!expired{return false,ErrCustodyCorrupt}
  if e=s.persistExpiredDisposition(key,r,proof);e!=nil{return false,e}
 case MixedSuffix:
  if retired&&!mixed{return false,ErrCustodyCorrupt}
  if e=s.persistMixedDisposition(key,r,proof);e!=nil{return false,e}
 }
 if !retired{
  // Check both receipt names before publishing the replay tombstone.
  // No payload is read or decoded again after B's independent proof.
  ready,e:=readReadyFile(filepath.Join(s.directory,key+".ready.json"),64<<10);if e!=nil{return false,e}
  source:=filepath.Join(s.directory,key+".receipt.json")
  receipt,e:=readReadyFile(source,64<<10);if e!=nil{return false,e}
  if !bytes.Equal(ready,receipt){return false,ErrCustodyCorrupt}
  // READY publication already made this immutable receipt's bytes
  // durable. Under the retirement lock, link that same inode into
  // retired rather than writing and syncing a duplicate receipt.
  // The directory barrier below still precedes every payload unlink.
  if e=os.Link(source,dest);e!=nil{
   if !errors.Is(e,os.ErrExist){return false,e}
   existing,x:=readReadyFile(dest,64<<10);if x!=nil{return false,x}
   if !bytes.Equal(existing,receipt){return false,ErrCustodyCorrupt}
  }
 }
 // Repeat this barrier even after restart with an existing tombstone.
 if e=syncDirectory(root);e!=nil{return false,e}
 // The pending intent is durable BEFORE any READY unlink. It survives
 // loss of the externally visible completion marker until that marker
 // has itself passed its directory durability barrier.
 if s.tiered!=nil{
  if e=s.beginTieredRecovery(key,r);e!=nil{return false,e}
 }
 for _,suffix:=range []string{".ready.json",".ndjson",".receipt.json"}{
  if e=os.Remove(filepath.Join(s.directory,key+suffix));e!=nil&&!errors.Is(e,os.ErrNotExist){return false,e}
 }
 if e=syncDirectory(s.directory);e!=nil{return false,e}
 if s.correlation!=nil{
  if e=s.publishCorrelationRetired(key,r);e!=nil{return false,e}
 }
 if s.tiered!=nil{
  if e=s.publishTieredCompletion(key,r);e!=nil{return false,e}
  if e=s.endTieredRecovery(key);e!=nil{return false,e}
 }
 return true,nil
}
// ReapVerified enumerates only pending B proofs, not historical receipts.
// The trusted B root must be a canonical, separately provisioned directory;
// its files must be immutable read-only regular objects.
func(s *ReadyCustody)ReapVerified(proofRoot string)(int,error){
 if s==nil||!s.retirement{return 0,ErrInvalidBatch}
 if s.tiered!=nil&&proofRoot!=s.tiered.BRoot{return 0,ErrInvalidBatch}
 if s.correlation!=nil&&proofRoot!=s.correlation.BRoot{return 0,ErrInvalidBatch}
 if !filepath.IsAbs(proofRoot)||filepath.Clean(proofRoot)!=proofRoot||proofRoot==s.directory||strings.HasPrefix(proofRoot,s.directory+"/"){return 0,ErrInvalidBatch}
 info,e:=os.Lstat(proofRoot);if e!=nil{return 0,e}
 if !info.IsDir()||info.Mode().Perm()!=0750{return 0,ErrCustodyCorrupt}
 f,e:=os.Open(proofRoot);if e!=nil{return 0,e};defer f.Close()
 n:=0
 for{
  entries,err:=f.ReadDir(128)
  for _,entry:=range entries{
   suffix:=""
   candidates:=[]string{VerifiedSuffix,ExpiredSuffix,MixedSuffix}
   if s.correlation!=nil{candidates=[]string{CorrelationVerificationSuffix}}
   for _,candidate:=range candidates{if strings.HasSuffix(entry.Name(),candidate){suffix=candidate;break}}
   if suffix==""{continue}
   key:=strings.TrimSuffix(entry.Name(),suffix)
   if !validRetirementKey(key){return n,ErrCustodyCorrupt}
   for _,other:=range candidates{
    if other==suffix{continue}
    if _,e:=os.Lstat(filepath.Join(proofRoot,key+other));e==nil{return n,ErrCustodyCorrupt}else if !errors.Is(e,os.ErrNotExist){return n,e}
   }
   max:=int64(65);if suffix==MixedSuffix{max=4096}
   proof,e:=readReadyFile(filepath.Join(proofRoot,entry.Name()),max)
   if errors.Is(e,os.ErrNotExist){continue};if e!=nil{return n,e}
   already,e:=RetiredComplete(s.directory,key);if e!=nil{return n,e}
   if already{
    if s.correlation==nil{continue}
    // Crash after READY fsync but before final retirement publication:
    // re-enter the idempotent receiver-owned authorization path.
    _,_,final,x:=ReadCorrelationRetired(s.directory,key,s.correlation.ContractSHA256)
    if x!=nil{return n,x};if final{continue}
   }
   kind:=suffix;if kind==CorrelationVerificationSuffix{kind=VerifiedSuffix}
   done,e:=s.retireWithProof(key,proof,kind);if e!=nil{return n,e}
   if done{n++}
  }
  if err!=nil{if errors.Is(err,io.EOF){return n,nil};return n,err}
 }
}

// Check the B-only directory before either service starts. Provisioning
// must enforce B ownership and receiver read-only mount; neither role
// changes the other role's permissions.
func CheckVerificationRoot(root string)error{
 if !filepath.IsAbs(root)||filepath.Clean(root)!=root||root=="/"{return ErrInvalidBatch}
 resolved,e:=filepath.EvalSymlinks(root);if e!=nil||resolved!=root{return ErrCustodyCorrupt}
 i,e:=os.Lstat(root);if e!=nil{return e}
 if !i.IsDir()||i.Mode().Perm()!=0750{return ErrCustodyCorrupt}
 return nil
}
func PublishVerificationProof(root,key string,r ReadyReceipt)error{
 if bulk.IsWirelessStream(string(r.Stream)){return ErrUnsupported}
 return publishExactVerificationProof(root,key,r)
}
func publishExactVerificationProof(root,key string,r ReadyReceipt)error{
 if !validRetirementKey(key){return ErrInvalidBatch}
 expected,e:=ReadyKey(r.SensorID,r.Stream,r.BatchID);if e!=nil||expected!=key{return ErrInvalidBatch}
 proof,e:=VerificationProof(r);if e!=nil{return e}
 path:=filepath.Join(root,key+VerifiedSuffix)
 created,e:=readyLink(root,path,proof);if e!=nil{return e}
 if !created{
  actual,e:=readReadyFile(path,65);if e!=nil{return e}
  if !bytes.Equal(actual,proof){return ErrCustodyCorrupt}
 }
 return syncDirectory(root)
}
// A tombstone is the receiver's durable retirement authorization. If a
// crash occurred between the unlink sequence and its directory fsync,
// finish cleanup at startup without requiring B to recreate its proof.
// Only pending temporary names are scanned, not the retired history.
func(s *ReadyCustody) RecoverRetired()error{
 if s.tiered!=nil{
  if e:=s.recoverTieredPending();e!=nil{return e}
 }
 f,e:=os.Open(s.directory);if e!=nil{return e};defer f.Close()
 for{
  entries,err:=f.ReadDir(128)
  for _,entry:=range entries{
   var key string
   for _,suffix:=range []string{".ready.json",".receipt.json",".ndjson"}{
    if strings.HasSuffix(entry.Name(),suffix){key=strings.TrimSuffix(entry.Name(),suffix);break}
   }
   if !validRetirementKey(key){continue}
   r,e:=ReadRetiredReceipt(s.directory,key)
   if errors.Is(e,os.ErrNotExist){continue};if e!=nil{return e}
   proof,e:=VerificationProof(r);if e!=nil{return e}
   expired,e:=ReadExpiredDisposition(s.directory,key,r);if e!=nil{return e}
   kind:=VerifiedSuffix
   if expired{kind=ExpiredSuffix;proof,e=ExpirationProof(r);if e!=nil{return e}}
   mixed,hasMixed,e:=ReadMixedDisposition(s.directory,key,r);if e!=nil{return e}
   if hasMixed{if expired{return ErrCustodyCorrupt};kind=MixedSuffix;proof,e=json.Marshal(mixed);if e!=nil{return e}}
   // A legacy receipt tombstone without a validated recovery intent
   // still requires the real external proofs. Never infer archive
   // authority from a legacy B-only tombstone.
   done,e:=s.retireWithProof(key,proof,kind);if e!=nil{return e};if !done{return fmt.Errorf("%w: incomplete retirement authorization for %s",ErrCustodyCorrupt,key)}
  }
  if err!=nil{if errors.Is(err,io.EOF){return nil};return err}
 }
}
