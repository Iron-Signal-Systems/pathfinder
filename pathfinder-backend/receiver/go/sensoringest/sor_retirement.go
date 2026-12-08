package sensoringest

import (
 "bytes"
 "errors"
 "fmt"
 "io"
 "os"
 "path/filepath"
 "strings"
)

const SoRPolicyFile=".sor-retirement-policy"
const sorEpoch="pathfinder-retirement-relational-b-v1"

// EnableSoRRetirement is an explicit offline policy transition, before
// HTTP admission. Stop the old receiver first. Historical tiered metadata
// is preserved; no archive payload or archive feed is deleted here.
// Unfinished archive retirement must be recovered using the old policy
// before transition. New batches use only the existing independent B proof.
func(s *ReadyCustody)EnableSoRRetirement(bRoot string)error{
 if s==nil||s.retirement||!s.allowV6{return ErrInvalidBatch}
 for _,root:=range []string{s.directory,bRoot}{if e:=CheckVerificationRoot(root);e!=nil{return e}}
 a,e:=os.Stat(s.directory);if e!=nil{return e}
 b,e:=os.Stat(bRoot);if e!=nil{return e}
 if os.SameFile(a,b)||strings.HasPrefix(s.directory,bRoot+"/")||strings.HasPrefix(bRoot,s.directory+"/"){return ErrInvalidBatch}
 marker:=[]byte(sorEpoch+"\n")
 path:=filepath.Join(s.directory,SoRPolicyFile)
 old,e:=readReadyFile(path,4096)
 if e==nil{
  if !bytes.Equal(old,marker){return ErrCustodyCorrupt}
  if e=syncDirectory(s.directory);e!=nil{return e}
  return s.enableRetirement()
 }
 if !errors.Is(e,os.ErrNotExist){return e}
 // Refuse unknown legacy policy values rather than overriding them.
 old,e=readReadyFile(filepath.Join(s.directory,TieredPolicyFile),4096)
 if e==nil{
  if !bytes.Equal(old,[]byte(tieredEpoch+"\n")){return ErrCustodyCorrupt}
  if e=s.checkTieredTransition();e!=nil{return e}
 }else if !errors.Is(e,os.ErrNotExist){return e}
 if _,e=readyLink(s.directory,path,marker);e!=nil{return e}
 old,e=readReadyFile(path,4096);if e!=nil{return e}
 if !bytes.Equal(old,marker){return ErrCustodyCorrupt}
 if e=syncDirectory(s.directory);e!=nil{return e}
 return s.enableRetirement()
}

// EnableWirelessRetirement admits only ordinary exact B proofs, after the
// existing SoR policy is established. It does not authorize age expiry.
func(s *ReadyCustody)EnableWirelessRetirement()error{
 if s==nil||!s.allowWireless||!s.retirement||s.tiered!=nil{return ErrInvalidBatch}
 if _,e:=os.Stat(filepath.Join(s.directory,SoRPolicyFile));e!=nil{return e}
 s.wirelessRetirement=true
 return nil
}

func(s *ReadyCustody)checkTieredTransition()error{
 // A one-time offline scan. Normal restart with the SoR marker never
 // rescans historical authorization files.
 f,e:=os.Open(s.directory);if e!=nil{return e}
 defer f.Close()
 for{
  entries,x:=f.ReadDir(128)
  for _,entry:=range entries{
   name:=entry.Name()
   if strings.HasPrefix(name,tieredPendingPrefix){return fmt.Errorf("unfinished tiered retirement: %w",ErrCustodyCorrupt)}
   for _,suffix:=range []string{".ready.json",".receipt.json",".ndjson"}{
    if !strings.HasSuffix(name,suffix){continue}
    key:=strings.TrimSuffix(name,suffix)
    if !validRetirementKey(key){return ErrCustodyCorrupt}
    if _,e=os.Lstat(filepath.Join(s.directory,RetiredDirectory,key+".receipt.json"));e==nil{return fmt.Errorf("unfinished retired custody: %w",ErrCustodyCorrupt)}else if !errors.Is(e,os.ErrNotExist){return e}
    break
   }
  }
  if errors.Is(x,io.EOF){break};if x!=nil{return x}
 }
 root:=filepath.Join(s.directory,RetiredDirectory)
 if e=CheckVerificationRoot(root);e!=nil{return e}
 f2,e:=os.Open(root);if e!=nil{return e};defer f2.Close()
 for{
  entries,x:=f2.ReadDir(128)
  for _,entry:=range entries{
   if !strings.HasSuffix(entry.Name(),TieredAuthorizationSuffix){continue}
   key:=strings.TrimSuffix(entry.Name(),TieredAuthorizationSuffix)
   if !validRetirementKey(key)||!entry.Type().IsRegular(){return ErrCustodyCorrupt}
   ok,e:=RetiredComplete(s.directory,key);if e!=nil{return e}
   if !ok{return fmt.Errorf("unfinished archive authorization: %w",ErrCustodyCorrupt)}
  }
  if errors.Is(x,io.EOF){return nil};if x!=nil{return x}
 }
}
