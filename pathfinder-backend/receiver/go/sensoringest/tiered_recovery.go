package sensoringest

import (
 "bytes"
 "errors"
 "io"
 "os"
 "path/filepath"
 "strings"
)

// A bounded pending journal in the receiver's own READY directory.
// Each entry is a hard link to the exact, already durable authorization.
// The receipt tombstone and authorization must be synced first. Only
// the receiver may create or remove these entries.
const tieredPendingPrefix=".tiered-pending-"

func(s *ReadyCustody)hasTieredRecovery(key string,r ReadyReceipt)(bool,error){
 if s==nil||s.tiered==nil||!validRetirementKey(key){return false,ErrInvalidBatch}
 pending:=filepath.Join(s.directory,tieredPendingPrefix+key)
 data,e:=readReadyFile(pending,64<<10)
 if errors.Is(e,os.ErrNotExist){return false,nil};if e!=nil{return false,e}
 root:=filepath.Join(s.directory,RetiredDirectory)
 _,authorization,e:=readAuthorization(root,key,r);if e!=nil{return false,e}
 if !bytes.Equal(data,authorization){return false,ErrCustodyCorrupt}
 pi,e:=os.Lstat(pending);if e!=nil{return false,e}
 ai,e:=os.Lstat(filepath.Join(root,key+TieredAuthorizationSuffix));if e!=nil{return false,e}
 if !os.SameFile(pi,ai){return false,ErrCustodyCorrupt}
 return true,nil
}

// Called only after validating all proofs or validating an existing
// intent, and after the receipt tombstone directory barrier.
func(s *ReadyCustody)beginTieredRecovery(key string,r ReadyReceipt)error{
 root:=filepath.Join(s.directory,RetiredDirectory)
 if _,_,e:=readAuthorization(root,key,r);e!=nil{return e}
 prior,e:=ReadRetiredReceipt(s.directory,key);if e!=nil{return e}
 if prior!=r{return ErrCustodyCorrupt}
 source:=filepath.Join(root,key+TieredAuthorizationSuffix)
 dest:=filepath.Join(s.directory,tieredPendingPrefix+key)
 if e=os.Link(source,dest);e!=nil&&!errors.Is(e,os.ErrExist){return e}
 ok,e:=s.hasTieredRecovery(key,r);if e!=nil{return e};if !ok{return ErrCustodyCorrupt}
 return syncDirectory(s.directory)
}

// Completion marker must be synced before the last recovery reference
// is removed. An interrupted removal merely leaves an idempotent intent.
func(s *ReadyCustody)endTieredRecovery(key string)error{
 if e:=os.Remove(filepath.Join(s.directory,tieredPendingPrefix+key));e!=nil&&!errors.Is(e,os.ErrNotExist){return e}
 return syncDirectory(s.directory)
}

// Startup processes only pending intent names, including a transaction
// whose READY payload and B proof are both gone. No historical scan.
func(s *ReadyCustody)recoverTieredPending()error{
 f,e:=os.Open(s.directory);if e!=nil{return e};defer f.Close()
 for{
  entries,x:=f.ReadDir(128)
  for _,entry:=range entries{
   if !strings.HasPrefix(entry.Name(),tieredPendingPrefix){continue}
   key:=strings.TrimPrefix(entry.Name(),tieredPendingPrefix)
   if !validRetirementKey(key)||!entry.Type().IsRegular(){return ErrCustodyCorrupt}
   r,e:=ReadRetiredReceipt(s.directory,key);if e!=nil{return e}
   ok,e:=s.hasTieredRecovery(key,r);if e!=nil{return e};if !ok{return ErrCustodyCorrupt}
   b,e:=VerificationProof(r);if e!=nil{return e}
   done,e:=s.RetireVerified(key,b);if e!=nil{return e};if !done{return ErrCustodyCorrupt}
  }
  if errors.Is(x,io.EOF){return nil};if x!=nil{return x}
 }
}
