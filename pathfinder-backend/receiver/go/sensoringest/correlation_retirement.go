package sensoringest

import (
 "bytes"
 "encoding/json"
 "errors"
 "os"
 "path/filepath"
 "strings"
)

const correlationEpoch = "pathfinder-retirement-relational-b-c-v1"
const CorrelationCompletionSuffix = ".correlation-committed.json"
const correlationAuthorizationSuffix = ".correlation-authorized.json"

type CorrelationRetirementConfig struct {
 BRoot string
 CRoot string
 // Exact approved retained representation contract digest.
 ContractSHA256 string
}

// CorrelationCompletion binds complete primary disposition, not derived
// relationship counts, to the exact independently verified original.
// Candidate supports complete originals only. Mixed/expired originals
// remain blocked until their separate disposition protocol is implemented.
type CorrelationCompletion struct {
 Format string `json:"format"`
 Key string `json:"key"`
 ReceiptSHA256 string `json:"receipt_sha256"`
 BProofSHA256 string `json:"b_proof_sha256"`
 ContractSHA256 string `json:"contract_sha256"`
 SourceRecords int64 `json:"source_records"`
 SummarizedRecords int64 `json:"summarized_records"`
 IndividualRecords int64 `json:"individual_records"`
}

// NewCorrelationCompletion is a serialization helper, not proof that a
// database commit occurred. Only the separately authorized C publisher
// may write completion files, after reading its durable atomic commit.
func NewCorrelationCompletion(r ReadyReceipt,contract string,summarized,individual int64)(CorrelationCompletion,error){
 var zero CorrelationCompletion
 key,e:=ReadyKey(r.SensorID,r.Stream,r.BatchID);if e!=nil{return zero,e}
 if r.Format!=ReadyFormat||!validRetirementKey(r.SHA256)||r.PayloadBytes<1||r.PayloadBytes>MaxBatchBytes||r.RecordCount<1||r.RecordCount>MaxBatchRecords||!validRetirementKey(contract)||summarized<0||individual<0||individual>int64(r.RecordCount)||summarized!=int64(r.RecordCount)-individual{return zero,ErrInvalidBatch}
 rb,e:=json.Marshal(r);if e!=nil{return zero,e}
 bp,e:=VerificationProof(r);if e!=nil{return zero,e}
 return CorrelationCompletion{Format:correlationEpoch,Key:key,ReceiptSHA256:tieredSHA(rb),BProofSHA256:tieredSHA(bp),ContractSHA256:contract,SourceRecords:int64(r.RecordCount),SummarizedRecords:summarized,IndividualRecords:individual},nil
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
// No command-line activation or live transition is supplied here.
func(s *ReadyCustody)EnableCorrelationRetirementCandidate(c CorrelationRetirementConfig)error{
 if s==nil||s.retirement||!s.allowV6||s.wirelessCandidate{return ErrInvalidBatch}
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
  expected,e:=NewCorrelationCompletion(r,c.ContractSHA256,committed.SummarizedRecords,committed.IndividualRecords)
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
 actual,e:=readReadyFile(filepath.Join(c.BRoot,key+VerifiedSuffix),65)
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
