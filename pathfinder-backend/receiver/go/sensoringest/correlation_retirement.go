package sensoringest

import (
 "bytes"
 "encoding/json"
 "errors"
 "os"
 "path/filepath"
 "strings"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
)

const correlationEpoch = "pathfinder-retirement-relational-b-c-terminal-v1"
const CorrelationVerificationSuffix = ".correlation-b-verified"
const CorrelationCompletionSuffix = ".correlation-committed.json"
const correlationAuthorizationSuffix = ".correlation-authorized.json"
const correlationRetiredSuffix = ".correlation-retired.json"

type CorrelationRetirementConfig struct {
 BRoot string
 CRoot string
 // Exact approved retained representation contract digest.
 ContractSHA256 string
}

// CorrelationCompletion binds complete primary disposition, not derived
// relationship counts, to the exact independently verified original.
// Every source record receives exactly one terminal disposition.
// Wireless report coverage is independent of primary record coverage.
type CorrelationCompletion struct {
 Format string `json:"format"`
 Key string `json:"key"`
 ReceiptSHA256 string `json:"receipt_sha256"`
 BProofSHA256 string `json:"b_proof_sha256"`
 ContractSHA256 string `json:"contract_sha256"`
 SourceRecords int64 `json:"source_records"`
 CorrelationDisposition
}

// CorrelationDisposition is shared by C publication and A reclamation.
// All six counts are serialized, even when zero; there is no older
// two-count decoding or compatibility representation.
type CorrelationDisposition struct {
 SummarizedRecords int64 `json:"summarized_records"`
 IndividualRecords int64 `json:"individual_records"`
 ExpiredRecords int64 `json:"expired_records"`
 SourceReports int64 `json:"source_reports"`
 RetainedReports int64 `json:"retained_reports"`
 ExpiredReports int64 `json:"expired_reports"`
}
func(d CorrelationDisposition) Validate(r ReadyReceipt)error{
 n:=int64(r.RecordCount)
 if n<1||d.SummarizedRecords<0||d.IndividualRecords<0||d.ExpiredRecords<0||d.ExpiredRecords>n||
 d.IndividualRecords>n-d.ExpiredRecords||d.SummarizedRecords!=n-d.ExpiredRecords-d.IndividualRecords{return ErrInvalidBatch}
 switch r.Stream{
 case "wifi","bluetooth_classic","bluetooth_le":
  if r.SchemaVersion!="1"||d.SourceReports<n||d.ExpiredReports<d.ExpiredRecords||d.ExpiredReports>d.SourceReports||
   d.RetainedReports<n-d.ExpiredRecords||d.RetainedReports!=d.SourceReports-d.ExpiredReports||
   (d.ExpiredRecords==0&&d.ExpiredReports!=0)||(d.ExpiredRecords==n&&d.RetainedReports!=0){return ErrInvalidBatch}
 case Observations:
  if r.SchemaVersion!="7"{return ErrUnsupported}
  fallthrough
 case Conntrack,Identity,Health:
  if d.SourceReports!=0||d.RetainedReports!=0||d.ExpiredReports!=0{return ErrInvalidBatch}
  if r.Stream!=Observations&&d.SummarizedRecords!=0{return ErrInvalidBatch}
 default:return ErrUnsupported
 }
 return nil
}

// NewCorrelationCompletion is a serialization helper, not proof that a
// database commit occurred. Only the separately authorized C publisher
// may write completion files, after reading its durable atomic commit.
func NewCorrelationCompletion(r ReadyReceipt,contract string,d CorrelationDisposition)(CorrelationCompletion,error){
 var zero CorrelationCompletion
 key,e:=ReadyKey(r.SensorID,r.Stream,r.BatchID);if e!=nil{return zero,e}
 if r.Stream==Observations&&r.SchemaVersion!="7"{return zero,ErrUnsupported}
 // READY streaming members use the bulk envelope limits, not the smaller
 // buffered ReadReady limits. The receiver, C publisher and retirement
 // reader must accept exactly the same admitted original dimensions.
 if r.Format!=ReadyFormat||!validRetirementKey(r.SHA256)||r.PayloadBytes<1||r.PayloadBytes>bulk.MaxMemberBytes||r.RecordCount<1||r.RecordCount>bulk.MaxMemberRecords||!validRetirementKey(contract){return zero,ErrInvalidBatch}
 if e=d.Validate(r);e!=nil{return zero,e}
 rb,e:=json.Marshal(r);if e!=nil{return zero,e}
 bp,e:=VerificationProof(r);if e!=nil{return zero,e}
 return CorrelationCompletion{Format:correlationEpoch,Key:key,ReceiptSHA256:tieredSHA(rb),BProofSHA256:tieredSHA(bp),ContractSHA256:contract,SourceRecords:int64(r.RecordCount),CorrelationDisposition:d},nil
}
func checkCorrelationRoots(ready string,c CorrelationRetirementConfig)error{
 if !validRetirementKey(c.ContractSHA256){return ErrInvalidBatch}
 roots:=[]string{ready,c.BRoot,c.CRoot}
 infos:=make([]os.FileInfo,0,3)
 for i,root:=range roots{
  if e:=CheckVerificationRoot(root);e!=nil{return e}
  info,e:=os.Stat(root);if e!=nil{return e}
  for j,prior:=range infos{
   if os.SameFile(info,prior)||strings.HasPrefix(root,roots[j]+"/")||strings.HasPrefix(roots[j],root+"/"){return ErrInvalidBatch}
  }
  if i>0&&root==ready{return ErrInvalidBatch}
  infos=append(infos,info)
 }
 return nil
}

// EnableCorrelationRetirementCandidate is deliberately fresh-root only.
// Reuses the existing SoR policy filename with a distinct epoch so older
// binaries reject it rather than silently reverting to B-only retirement.
// Root ownership/read-only mount separation is an external deployment gate.
// Explicit runtime mode may invoke this gate; no live transition is supplied.
func(s *ReadyCustody)EnableCorrelationRetirementCandidate(c CorrelationRetirementConfig)error{
 if s==nil||s.retirement||!s.allowV7||s.wirelessCandidate{return ErrInvalidBatch}
 if e:=checkCorrelationRoots(s.directory,c);e!=nil{return e}
 path:=filepath.Join(s.directory,SoRPolicyFile)
 marker:=[]byte(correlationEpoch+"\n"+c.ContractSHA256+"\n")
 old,e:=readReadyFile(path,4096)
 if errors.Is(e,os.ErrNotExist){
  // No existing READY, retired or archive policy may be adopted.
  entries,x:=os.ReadDir(s.directory);if x!=nil{return x}
  if len(entries)!=0{return ErrCustodyCorrupt}
  if _,e=readyLink(s.directory,path,marker);e!=nil{return e}
  old,e=readReadyFile(path,4096)
 }
 if e!=nil{return e}
 if !bytes.Equal(old,marker){return ErrCustodyCorrupt}
 if e=syncDirectory(s.directory);e!=nil{return e}
 s.correlation=&c
 return s.enableRetirement()
}

// requireCorrelationCommit executes under the receiver retirement lock.
// Persist exact authorization before the existing durable receipt tombstone.
// Recovery after tombstone publication needs only receiver-owned pins.
func(s *ReadyCustody)requireCorrelationCommit(key string,r ReadyReceipt,bProof []byte,retired bool)(bool,error){
 c:=s.correlation
 if c==nil||!validRetirementKey(key){return false,ErrInvalidBatch}
 root:=filepath.Join(s.directory,RetiredDirectory)
 path:=filepath.Join(root,key+correlationAuthorizationSuffix)
 var committed CorrelationCompletion
 check:=func()error{
  expected,e:=NewCorrelationCompletion(r,c.ContractSHA256,committed.CorrelationDisposition)
  if e!=nil{return e}
  if committed!=expected||committed.Key!=key||committed.BProofSHA256!=tieredSHA(bProof){return ErrCustodyCorrupt}
  return nil
 }
 if retired {
  if _,e:=readCanonicalTiered(root,key,correlationAuthorizationSuffix,&committed);e!=nil{return false,e}
  if e:=check();e!=nil{return false,e}
  return true,syncDirectory(root)
 }
 // A proof supplied to RetireVerified is not a trusted B-root file.
 actual,e:=readReadyFile(filepath.Join(c.BRoot,key+CorrelationVerificationSuffix),65)
 if errors.Is(e,os.ErrNotExist){return false,nil};if e!=nil{return false,e}
 if !bytes.Equal(actual,bProof){return false,ErrCustodyCorrupt}
 raw,e:=readCanonicalTiered(c.CRoot,key,CorrelationCompletionSuffix,&committed)
 if errors.Is(e,os.ErrNotExist){return false,nil};if e!=nil{return false,e}
 if e=check();e!=nil{return false,e}
 created,e:=readyLink(root,path,raw);if e!=nil{return false,e}
 if !created{
  prior,x:=readReadyFile(path,64<<10);if x!=nil{return false,x}
  if !bytes.Equal(prior,raw){return false,ErrCustodyCorrupt}
 }
 return true,syncDirectory(root)
}

// PublishCorrelationVerificationProof is for the independently verified
// staging epoch only. It cannot be consumed by a legacy B-only reaper.
// The caller must have just completed independent readback successfully.
// B root ownership and C/receiver read-only mounts are deployment gates.
func PublishCorrelationVerificationProof(root,key string,r ReadyReceipt)error{
 if e:=CheckVerificationRoot(root);e!=nil{return e}
 expected,e:=ReadyKey(r.SensorID,r.Stream,r.BatchID);if e!=nil||expected!=key{return ErrInvalidBatch}
 proof,e:=VerificationProof(r);if e!=nil{return e}
 path:=filepath.Join(root,key+CorrelationVerificationSuffix)
 created,e:=readyLink(root,path,proof);if e!=nil{return e}
 if !created{
  old,x:=readReadyFile(path,65);if x!=nil{return x};if !bytes.Equal(old,proof){return ErrCustodyCorrupt}
 }
 return syncDirectory(root)
}

// ReadCorrelationVerificationProof is C's trusted read-only B handoff.
// A caller-supplied digest cannot substitute for the B-owned file.
func ReadCorrelationVerificationProof(root,key string,r ReadyReceipt)([]byte,error){
 if e:=CheckVerificationRoot(root);e!=nil{return nil,e}
 expected,e:=ReadyKey(r.SensorID,r.Stream,r.BatchID);if e!=nil||expected!=key{return nil,ErrInvalidBatch}
 proof,e:=readReadyFile(filepath.Join(root,key+CorrelationVerificationSuffix),65);if e!=nil{return nil,e}
 want,e:=VerificationProof(r);if e!=nil{return nil,e}
 if !bytes.Equal(proof,want){return nil,ErrCustodyCorrupt}
 return proof,nil
}

// CheckCorrelationPublicationRoots checks the same isolation contract as
// receiver startup. OS ownership and read-only mounts are provisioned
// separately; this does not confer database or filesystem authority.
func CheckCorrelationPublicationRoots(ready,broot,croot,contract string)error{
 return checkCorrelationRoots(ready,CorrelationRetirementConfig{BRoot:broot,CRoot:croot,ContractSHA256:contract})
}

// PublishCorrelationCompletion serializes an already committed C
// disposition. The caller MUST read durable database coverage first.
// Publication cannot replace an existing conflicting completion.
func PublishCorrelationCompletion(root string,r ReadyReceipt,contract string,d CorrelationDisposition)error{
 if e:=CheckVerificationRoot(root);e!=nil{return e}
 c,e:=NewCorrelationCompletion(r,contract,d);if e!=nil{return e}
 raw,e:=json.Marshal(c);if e!=nil{return e}
 path:=filepath.Join(root,c.Key+CorrelationCompletionSuffix)
 created,e:=readyLink(root,path,raw);if e!=nil{return e}
 if !created{
  prior,x:=readReadyFile(path,64<<10);if x!=nil{return x}
  if !bytes.Equal(prior,raw){return ErrCustodyCorrupt}
 }
 return syncDirectory(root)
}

// ReadCorrelationCompletion validates canonical bytes, exact receipt,
// contract and count conservation. The root must be C-owned and mounted
// read-only by consumers. This is not a substitute for SQL commit checks
// by the C publisher or reclaimer.
func ReadCorrelationCompletion(root,key string,r ReadyReceipt,contract string)(CorrelationCompletion,error){
 var c CorrelationCompletion
 if e:=CheckVerificationRoot(root);e!=nil{return c,e}
 if !validRetirementKey(key){return c,ErrInvalidBatch}
 if _,e:=readCanonicalTiered(root,key,CorrelationCompletionSuffix,&c);e!=nil{return CorrelationCompletion{},e}
 want,e:=NewCorrelationCompletion(r,contract,c.CorrelationDisposition)
 if e!=nil{return CorrelationCompletion{},e}
 if c!=want||c.Key!=key{return CorrelationCompletion{},ErrCustodyCorrupt}
 return c,nil
}

// RejectCorrelationCustodyEpoch prevents ordinary receiver CLI modes
// (including preservation-only mode) from opening a retained custody
// root without its pinned B+C retirement contract. Existing SoR and
// tiered epochs are unchanged.
func RejectCorrelationCustodyEpoch(directory string)error{
 raw,e:=readReadyFile(filepath.Join(directory,SoRPolicyFile),4096)
 if errors.Is(e,os.ErrNotExist){return nil};if e!=nil{return e}
 if bytes.HasPrefix(raw,[]byte("pathfinder-retirement-relational-b-c-")){return ErrUnsupported}
 return nil
}

// ReadCorrelationRetired validates the receiver-owned final retirement
// marker against its immutable authorization and retired receipt. Missing
// final marker means cleanup is not yet authorized. No external B/C
// proof file is needed to recover a completed receiver retirement.
func ReadCorrelationRetired(directory,key,contract string)(ReadyReceipt,CorrelationCompletion,bool,error){
 var r ReadyReceipt;var c CorrelationCompletion
 if !validRetirementKey(key)||!validRetirementKey(contract){return r,c,false,ErrInvalidBatch}
 root:=filepath.Join(directory,RetiredDirectory)
 raw,e:=readCanonicalTiered(root,key,correlationRetiredSuffix,&c)
 if errors.Is(e,os.ErrNotExist){return r,c,false,nil};if e!=nil{return r,c,false,e}
 r,e=ReadRetiredReceipt(directory,key);if e!=nil{return r,c,false,e}
 want,e:=NewCorrelationCompletion(r,contract,c.CorrelationDisposition);if e!=nil{return r,c,false,e}
 if c!=want||c.Key!=key{return r,c,false,ErrCustodyCorrupt}
 authorization,e:=readReadyFile(filepath.Join(root,key+correlationAuthorizationSuffix),64<<10);if e!=nil{return r,c,false,e}
 if !bytes.Equal(raw,authorization){return r,c,false,ErrCustodyCorrupt}
 // Final marker is published only after the READY directory barrier.
 // Any surviving temporary source name is an integrity violation.
 done,e:=RetiredComplete(directory,key);if e!=nil{return r,c,false,e}
 if !done{return r,c,false,ErrCustodyCorrupt}
 return r,c,true,nil
}

// The source unlink and READY directory fsync have already completed.
// A durable, receiver-owned copy of the exact C authorization allows
// B and C to validate the receiver cleanup independently of each other.
func(s *ReadyCustody)publishCorrelationRetired(key string,r ReadyReceipt)error{
 if s.correlation==nil||!validRetirementKey(key){return ErrInvalidBatch}
 root:=filepath.Join(s.directory,RetiredDirectory)
 var c CorrelationCompletion
 raw,e:=readCanonicalTiered(root,key,correlationAuthorizationSuffix,&c);if e!=nil{return e}
 want,e:=NewCorrelationCompletion(r,s.correlation.ContractSHA256,c.CorrelationDisposition);if e!=nil{return e}
 if c!=want||c.Key!=key{return ErrCustodyCorrupt}
 path:=filepath.Join(root,key+correlationRetiredSuffix)
 created,e:=readyLink(root,path,raw);if e!=nil{return e}
 if !created{prior,x:=readReadyFile(path,64<<10);if x!=nil{return x};if !bytes.Equal(prior,raw){return ErrCustodyCorrupt}}
 return syncDirectory(root)
}
