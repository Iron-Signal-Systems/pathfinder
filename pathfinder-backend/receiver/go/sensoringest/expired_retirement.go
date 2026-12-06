package sensoringest

import (
 "bytes"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "os"
 "path/filepath"
)

// ExpiredSuffix is a separate B-owned authorization and a receiver-owned
// disposition. It must never be interpreted as relational acceptance.
const ExpiredSuffix=".expired"

// ExpirationProof binds the same immutable receipt to a distinct outcome.
// B must independently verify every original record and the committed
// admission floor before publication. Receiver is the only payload owner.
func ExpirationProof(r ReadyReceipt)([]byte,error){
 if !r.HasObservedRange()||r.FirstObservedAt.After(r.LastObservedAt){return nil,ErrInvalidBatch}
 b,e:=json.Marshal(r);if e!=nil{return nil,e}
 h:=sha256.Sum256(append([]byte("pathfinder-retention-b-expired-v1\x00"),b...))
 return []byte(hex.EncodeToString(h[:])+"\n"),nil
}
func PublishExpirationProof(root,key string,r ReadyReceipt)error{
 if e:=CheckVerificationRoot(root);e!=nil{return e}
 expected,e:=ReadyKey(r.SensorID,r.Stream,r.BatchID);if e!=nil||key!=expected{return ErrInvalidBatch}
 proof,e:=ExpirationProof(r);if e!=nil{return e}
 path:=filepath.Join(root,key+ExpiredSuffix)
 created,e:=readyLink(root,path,proof);if e!=nil{return e}
 if !created{
  actual,e:=readReadyFile(path,65);if e!=nil{return e}
  if !bytes.Equal(actual,proof){return ErrCustodyCorrupt}
 }
 return syncDirectory(root)
}
func(s *ReadyCustody)persistExpiredDisposition(key string,r ReadyReceipt,proof []byte)error{
 root:=filepath.Join(s.directory,RetiredDirectory)
 path:=filepath.Join(root,key+ExpiredSuffix)
 created,e:=readyLink(root,path,proof);if e!=nil{return e}
 if !created{
  ok,e:=ReadExpiredDisposition(s.directory,key,r);if e!=nil{return e};if !ok{return ErrCustodyCorrupt}
 }
 return syncDirectory(root)
}
// ReadExpiredDisposition validates the receiver-owned sidecar against
// the exact original. A sidecar alone is not a completed retirement.
func ReadExpiredDisposition(directory,key string,r ReadyReceipt)(bool,error){
 expected,e:=ReadyKey(r.SensorID,r.Stream,r.BatchID);if e!=nil||key!=expected{return false,ErrInvalidBatch}
 actual,e:=readReadyFile(filepath.Join(directory,RetiredDirectory,key+ExpiredSuffix),65)
 if errors.Is(e,os.ErrNotExist){return false,nil};if e!=nil{return false,e}
 want,e:=ExpirationProof(r);if e!=nil{return false,e}
 if !bytes.Equal(actual,want){return false,ErrCustodyCorrupt}
 return true,nil
}

func ExpirationProofPublished(root,key string,r ReadyReceipt)(bool,error){
 expected,e:=ReadyKey(r.SensorID,r.Stream,r.BatchID);if e!=nil||expected!=key{return false,ErrInvalidBatch}
 actual,e:=readReadyFile(filepath.Join(root,key+ExpiredSuffix),65)
 if errors.Is(e,os.ErrNotExist){return false,nil};if e!=nil{return false,e}
 want,e:=ExpirationProof(r);if e!=nil{return false,e}
 if !bytes.Equal(actual,want){return false,ErrCustodyCorrupt}
 return true,nil
}
