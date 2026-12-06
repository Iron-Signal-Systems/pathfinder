package sensoringest

// Tiered retirement is deliberately independent of the archive modules:
// receiver imports no database or archive writer implementation.
import (
 "bytes"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "fmt"
 "os"
 "path/filepath"
 "strings"
)

const TieredPolicyFile=".retirement-policy"
const tieredEpoch="pathfinder-retirement-archive-catalog-v2"
const TieredAuthorizationSuffix=".tiered-authorized.json"

type TieredRetirementConfig struct {
 BRoot string
 CompletionRoot string
 ArchiveProofRoot string
 CatalogAckRoot string
}
type archiveCompletion struct {
 Format string `json:"format"`
 Key string `json:"key"`
 ManifestSHA256 string `json:"manifest_sha256"`
}
type archiveProof struct {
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
type catalogAck struct {
 Format string `json:"format"`
 Key string `json:"key"`
 ManifestSHA256 string `json:"manifest_sha256"`
 ProofSHA256 string `json:"proof_sha256"`
 MembershipSHA256 string `json:"membership_sha256"`
}
type tieredAuthorization struct {
 Policy string `json:"policy"`
 Key string `json:"key"`
 ReceiptSHA256 string `json:"receipt_sha256"`
 BSHA256 string `json:"b_sha256"`
 CompletionSHA256 string `json:"completion_sha256"`
 ArchiveProofSHA256 string `json:"archive_proof_sha256"`
 CatalogAckSHA256 string `json:"catalog_ack_sha256"`
 MembershipSHA256 string `json:"membership_sha256"`
}
func tieredSHA(b []byte)string{h:=sha256.Sum256(b);return hex.EncodeToString(h[:])}

func tieredRoots(ready string,c TieredRetirementConfig)error{
 roots:=[]string{ready,c.BRoot,c.CompletionRoot,c.ArchiveProofRoot,c.CatalogAckRoot}
 infos:=make([]os.FileInfo,0,len(roots))
 for _,root:=range roots{
  if e:=CheckVerificationRoot(root);e!=nil{return e}
  info,e:=os.Lstat(root);if e!=nil{return e}
  for i,prior:=range infos{
   a:=roots[i]
   if os.SameFile(info,prior)||root==a||strings.HasPrefix(root,a+"/")||strings.HasPrefix(a,root+"/"){return ErrInvalidBatch}
  }
  infos=append(infos,info)
 }
 return nil
}

// EnableTieredRetirement must run before HTTP admission. The receiver
// owns the policy marker and retirement journal; all four input roots
// are separately provisioned and read-only to receiver. Once enabled,
// this binary refuses B-only retirement even after restart.
func(s *ReadyCustody)EnableTieredRetirement(c TieredRetirementConfig)error{
 if s==nil||s.retirement{return ErrInvalidBatch}
 if _,e:=os.Lstat(filepath.Join(s.directory,SoRPolicyFile));e==nil{return fmt.Errorf("SoR retirement policy already enabled")}else if !os.IsNotExist(e){return e}
 if e:=tieredRoots(s.directory,c);e!=nil{return e}
 marker:=[]byte(tieredEpoch+"\n")
 path:=filepath.Join(s.directory,TieredPolicyFile)
 created,e:=readyLink(s.directory,path,marker);if e!=nil{return e}
 if !created{
  old,e:=readReadyFile(path,4096);if e!=nil{return e}
  if !bytes.Equal(old,marker){return ErrCustodyCorrupt}
 }
 if e=syncDirectory(s.directory);e!=nil{return e}
 s.tiered=&c
 return s.enableRetirement()
}

func readCanonicalTiered(root,key,suffix string,out any)([]byte,error){
 b,e:=readReadyFile(filepath.Join(root,key+suffix),64<<10);if e!=nil{return nil,e}
 if e=json.Unmarshal(b,out);e!=nil{return nil,e}
 canonical,e:=json.Marshal(out);if e!=nil{return nil,e}
 if !bytes.Equal(b,canonical){return nil,ErrCustodyCorrupt}
 return b,nil
}

// Called under the receiver retirement lock. No cold payload read or
// SQL transaction occurs under this lock. Actual input proof files
// are required before the receiver creates a durable recovery intent.
// Only a validated receiver-owned intent permits subsequent recovery.
func(s *ReadyCustody)requireTieredProofs(key string,r ReadyReceipt,bExpected []byte)error{
 c:=s.tiered
 if c==nil||!validRetirementKey(key){return ErrInvalidBatch}
 b,e:=readReadyFile(filepath.Join(c.BRoot,key+VerifiedSuffix),65);if e!=nil{return e}
 if !bytes.Equal(b,bExpected){return ErrCustodyCorrupt}
 var completion archiveCompletion
 cb,e:=readCanonicalTiered(c.CompletionRoot,key,".archive-published.json",&completion);if e!=nil{return e}
 if completion.Format!="pathfinder-cold-writer-completion-v1"||completion.Key!=key||!validRetirementKey(completion.ManifestSHA256){return ErrCustodyCorrupt}
 var proof archiveProof
 pb,e:=readCanonicalTiered(c.ArchiveProofRoot,key,".archive-verified.json",&proof);if e!=nil{return e}
 rb,e:=json.Marshal(r);if e!=nil{return e}
 receiptSHA:=tieredSHA(rb)
 if proof.Format!="pathfinder-cold-readback-v2"||proof.Key!=key||proof.ReceiptSHA256!=receiptSHA||proof.ManifestSHA256!=completion.ManifestSHA256||proof.OriginalSHA256!=r.SHA256||proof.OriginalBytes!=int64(r.PayloadBytes)||proof.Records!=int64(r.RecordCount)||!validRetirementKey(proof.EncodedSHA256)||proof.EncodedBytes<1||proof.EncodedBytes>1090519040||!validRetirementKey(proof.MembershipSHA256){return ErrCustodyCorrupt}
 var ack catalogAck
 ab,e:=readCanonicalTiered(c.CatalogAckRoot,key,".catalog-registered.json",&ack);if e!=nil{return e}
 if ack.Format!="pathfinder-archive-catalog-registered-v1"||ack.Key!=key||ack.ManifestSHA256!=completion.ManifestSHA256||ack.ProofSHA256!=tieredSHA(pb)||ack.MembershipSHA256!=proof.MembershipSHA256{return ErrCustodyCorrupt}
 // Persist the policy epoch and exact evidence pins before any receipt
 // tombstone or payload unlink. Reconcile exact replay only.
 authorization:=tieredAuthorization{Policy:tieredEpoch,Key:key,ReceiptSHA256:receiptSHA,BSHA256:tieredSHA(b),CompletionSHA256:tieredSHA(cb),ArchiveProofSHA256:tieredSHA(pb),CatalogAckSHA256:tieredSHA(ab),MembershipSHA256:proof.MembershipSHA256}
 data,e:=json.Marshal(authorization);if e!=nil{return e}
 root:=filepath.Join(s.directory,RetiredDirectory)
 path:=filepath.Join(root,key+TieredAuthorizationSuffix)
 created,e:=readyLink(root,path,data);if e!=nil{return e}
 if !created{
  prior,e:=readReadyFile(path,64<<10);if e!=nil{return e}
  if !bytes.Equal(prior,data){return fmt.Errorf("%w: retirement authorization conflict",ErrCustodyCorrupt)}
 }
 return syncDirectory(root)
}
