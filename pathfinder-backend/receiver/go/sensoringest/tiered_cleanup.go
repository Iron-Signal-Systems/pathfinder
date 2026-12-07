package sensoringest

// Completed retirement is distinct from permission to begin retirement.
// Only the receiver publishes the completion marker, after its READY
// directory has been synced following all unlinks.
import (
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "io"
 "os"
 "path/filepath"
 "strings"
)

const TieredCompletionSuffix=".tiered-retired.json"
const tieredCompletionFormat="pathfinder-tiered-retired-v1"

type tieredCompletion struct {
 Format string `json:"format"`
 Key string `json:"key"`
 Policy string `json:"policy"`
 AuthorizationSHA256 string `json:"authorization_sha256"`
 ReceiptSHA256 string `json:"receipt_sha256"`
}

type TieredCleanupPins struct {
 Writer string
 ArchiveProof string
 Membership string
 CatalogAck string
}

func readAuthorization(root,key string,r ReadyReceipt)(tieredAuthorization,[]byte,error){
 var a tieredAuthorization
 b,e:=readCanonicalTiered(root,key,TieredAuthorizationSuffix,&a);if e!=nil{return a,nil,e}
 rb,e:=json.Marshal(r);if e!=nil{return a,nil,e}
 bp,e:=VerificationProof(r);if e!=nil{return a,nil,e}
 if a.Policy!=tieredEpoch||a.Key!=key||a.ReceiptSHA256!=tieredSHA(rb)||a.BSHA256!=tieredSHA(bp)||!validRetirementKey(a.CompletionSHA256)||!validRetirementKey(a.ArchiveProofSHA256)||!validRetirementKey(a.CatalogAckSHA256)||!validRetirementKey(a.MembershipSHA256){return a,nil,ErrCustodyCorrupt}
 return a,b,nil
}
func(s *ReadyCustody)publishTieredCompletion(key string,r ReadyReceipt)error{
 root:=filepath.Join(s.directory,RetiredDirectory)
 a,b,e:=readAuthorization(root,key,r);if e!=nil{return e}
 c:=tieredCompletion{Format:tieredCompletionFormat,Key:key,Policy:tieredEpoch,AuthorizationSHA256:tieredSHA(b),ReceiptSHA256:a.ReceiptSHA256}
 data,e:=json.Marshal(c);if e!=nil{return e}
 dest:=filepath.Join(root,key+TieredCompletionSuffix)
 created,e:=readyLink(root,dest,data);if e!=nil{return e}
 if !created{
  old,e:=readReadyFile(dest,64<<10);if e!=nil{return e}
  if !bytes.Equal(old,data){return ErrCustodyCorrupt}
 }
 return syncDirectory(root)
}

// ReadTieredCleanupPins reads only receiver-owned immutable metadata.
// Missing completion, including legacy-only tombstones, is not authority.
// No recursive scan, no payload read, no writes to the receiver.
func ReadTieredCleanupPins(ready,key string)(TieredCleanupPins,bool,error){
 var zero TieredCleanupPins
 if !validRetirementKey(key){return zero,false,ErrInvalidBatch}
 root:=filepath.Join(ready,RetiredDirectory)
 var c tieredCompletion
 _,e:=readCanonicalTiered(root,key,TieredCompletionSuffix,&c)
 if errors.Is(e,os.ErrNotExist){return zero,false,nil};if e!=nil{return zero,false,e}
 r,e:=ReadRetiredReceipt(ready,key);if e!=nil{return zero,false,e}
 a,b,e:=readAuthorization(root,key,r);if e!=nil{return zero,false,e}
 if c.Format!=tieredCompletionFormat||c.Key!=key||c.Policy!=tieredEpoch||c.AuthorizationSHA256!=tieredSHA(b)||c.ReceiptSHA256!=a.ReceiptSHA256{return zero,false,ErrCustodyCorrupt}
 for _,suffix:=range []string{".ready.json",".receipt.json",".ndjson"}{
  if _,e=os.Lstat(filepath.Join(ready,key+suffix));e==nil{return zero,false,ErrCustodyCorrupt}else if !errors.Is(e,os.ErrNotExist){return zero,false,e}
 }
 return TieredCleanupPins{Writer:a.CompletionSHA256,ArchiveProof:a.ArchiveProofSHA256,Membership:a.MembershipSHA256,CatalogAck:a.CatalogAckSHA256},true,nil
}

type FeedRole string
const (
 WriterFeed FeedRole="writer"
 ArchiveVerifierFeed FeedRole="archive-verifier"
 CatalogFeed FeedRole="catalog"
)

// ReclaimTieredFeed is called by each feed owner, serialized with that
// role's publication/consumption pass. Only its own temporary metadata
// root is writable; receiver READY is mounted read-only. No B cleanup
// here: B retains its existing ownership and checkpoint reconciliation.
// Partial cleanup is safe: every remaining object is independently
// authorized by the receiver's permanent completion pins.
func ReclaimTieredFeed(ctx context.Context,ready,root string,role FeedRole)(int,error){
 if ctx==nil{return 0,ErrInvalidBatch}
 if e:=CheckVerificationRoot(ready);e!=nil{return 0,e}
 if e:=CheckVerificationRoot(root);e!=nil{return 0,e}
 if ready==root||strings.HasPrefix(ready,root+"/")||strings.HasPrefix(root,ready+"/"){return 0,ErrInvalidBatch}
 ri,e:=os.Stat(ready);if e!=nil{return 0,e}
 fi,e:=os.Stat(root);if e!=nil{return 0,e}
 if os.SameFile(ri,fi){return 0,ErrInvalidBatch}
 var suffixes []string
 switch role{
 case WriterFeed:suffixes=[]string{".archive-published.json"}
 case ArchiveVerifierFeed:suffixes=[]string{".archive-verified.json",".archive-membership.json"}
 case CatalogFeed:suffixes=[]string{".catalog-registered.json"}
 default:return 0,ErrInvalidBatch
 }
 f,e:=os.Open(root);if e!=nil{return 0,e};defer f.Close()
 count:=0
 for{
  if e=ctx.Err();e!=nil{return count,e}
  entries,x:=f.ReadDir(128)
  for _,entry:=range entries{
   if e=ctx.Err();e!=nil{return count,e}
   name:=entry.Name()
   var suffix string
   for _,candidate:=range suffixes{if strings.HasSuffix(name,candidate){suffix=candidate;break}}
   if suffix==""{continue}
   key:=strings.TrimSuffix(name,suffix)
   if !validRetirementKey(key)||!entry.Type().IsRegular(){return count,ErrCustodyCorrupt}
   pins,complete,e:=ReadTieredCleanupPins(ready,key);if e!=nil{return count,e}
   if !complete{continue}
   expected:=pins.Writer
   limit:=int64(64<<10)
   switch suffix{
   case ".archive-verified.json":expected=pins.ArchiveProof
   case ".archive-membership.json":expected=pins.Membership;limit=64<<20
   case ".catalog-registered.json":expected=pins.CatalogAck
   }
   path:=filepath.Join(root,name)
   data,e:=readReadyFile(path,limit)
   if errors.Is(e,os.ErrNotExist){continue};if e!=nil{return count,e}
   if tieredSHA(data)!=expected{return count,ErrCustodyCorrupt}
   if e=os.Remove(path);e!=nil{return count,e}
   if e=syncDirectory(root);e!=nil{return count,e}
   count++
  }
  if errors.Is(x,io.EOF){return count,nil};if x!=nil{return count,x}
 }
}
