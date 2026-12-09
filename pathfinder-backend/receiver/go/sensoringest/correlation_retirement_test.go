package sensoringest

import(
 "encoding/json"
 "errors"
 "os"
 "path/filepath"
 "strings"
 "testing"
)
func correlationRoot(t *testing.T)string{
 t.Helper();p:=t.TempDir();if e:=os.Chmod(p,0750);e!=nil{t.Fatal(e)};return p
}
func TestCorrelationRetirementCandidate(t *testing.T){
 dir:=correlationRoot(t);broot:=correlationRoot(t);croot:=correlationRoot(t)
 cfg:=CorrelationRetirementConfig{BRoot:broot,CRoot:croot,ContractSHA256:strings.Repeat("a",64)}
 s,e:=OpenReadyCustodyV7Wireless(dir);if e!=nil{t.Fatal(e)}
 if e=s.EnableCorrelationRetirementCandidate(cfg);e!=nil{t.Fatal(e)}
 if e=RejectCorrelationCustodyEpoch(dir);!errors.Is(e,ErrUnsupported){t.Fatal("legacy runtime accepted retained root",e)}
 batch:=Batch{SensorID:"test",Stream:Conntrack,SchemaVersion:"1",BatchID:"c-gate",Payload:[]byte("{\"record_type\":\"conntrack_event\",\"schema_version\":\"1\",\"observed_at\":\"2026-11-20T10:00:00Z\",\"event_type\":\"new\",\"original\":{},\"reply\":{},\"original_counters\":{},\"reply_counters\":{}}\n")}
 if _,e=s.Preserve(batch);e!=nil{t.Fatal(e)}
 key,_:=ReadyKey(batch.SensorID,batch.Stream,batch.BatchID)
 r,e:=ReadReadyReceipt(dir,key);if e!=nil{t.Fatal(e)}
 proof,e:=VerificationProof(r);if e!=nil{t.Fatal(e)}
 if done,e:=s.RetireVerified(key,proof);done||e!=nil{t.Fatal("untrusted B proof",done,e)}
 if e=PublishCorrelationVerificationProof(broot,key,r);e!=nil{t.Fatal(e)}
 if done,e:=s.RetireVerified(key,proof);done||e!=nil{t.Fatal("B only",done,e)}
 if n,e:=s.ReapVerified(broot);n!=0||e!=nil{t.Fatal("B-only reaping",n,e)}
 if got,e:=ReadCorrelationVerificationProof(broot,key,r);e!=nil||string(got)!=string(proof){t.Fatal("handoff",e)}
 if _,e:=os.Stat(filepath.Join(broot,key+VerifiedSuffix));!errors.Is(e,os.ErrNotExist){t.Fatal("legacy proof emitted",e)}
 if _,_,e=ReadReady(dir,key);e!=nil{t.Fatal(e)}
 c,e:=NewCorrelationCompletion(r,cfg.ContractSHA256,0,1);if e!=nil{t.Fatal(e)}
 path:=filepath.Join(croot,key+CorrelationCompletionSuffix)
 write:=func(v CorrelationCompletion){
  t.Helper();raw,x:=json.Marshal(v);if x!=nil{t.Fatal(x)}
  if _,x=readyLink(croot,path,raw);x!=nil{t.Fatal(x)}
  if x=syncDirectory(croot);x!=nil{t.Fatal(x)}
 }
 invalid:=c;invalid.IndividualRecords=0;write(invalid)
 if done,e:=s.RetireVerified(key,proof);done||e==nil{t.Fatal("incomplete C accepted",done,e)}
 if e=os.Remove(path);e!=nil{t.Fatal(e)}
 invalid=c;invalid.ContractSHA256=strings.Repeat("b",64);write(invalid)
 if done,e:=s.RetireVerified(key,proof);done||e==nil{t.Fatal("wrong contract accepted",done,e)}
 if e=os.Remove(path);e!=nil{t.Fatal(e)}
 if e=PublishCorrelationCompletion(croot,r,cfg.ContractSHA256,0,1);e!=nil{t.Fatal(e)}
 if e=PublishCorrelationCompletion(croot,r,cfg.ContractSHA256,0,1);e!=nil{t.Fatal("idempotent publication",e)}
 if got,e:=ReadCorrelationCompletion(croot,key,r,cfg.ContractSHA256);e!=nil||got!=c{t.Fatal(got,e)}
 if e=PublishCorrelationCompletion(croot,r,cfg.ContractSHA256,1,0);e==nil{t.Fatal("conflicting publication accepted")}
 // Simulate crash after durable authorization and receipt link, before unlink.
 if ok,e:=s.requireCorrelationCommit(key,r,proof,false);!ok||e!=nil{t.Fatal(ok,e)}
 if e=os.Link(filepath.Join(dir,key+".receipt.json"),filepath.Join(dir,RetiredDirectory,key+".receipt.json"));e!=nil{t.Fatal(e)}
 if e=syncDirectory(filepath.Join(dir,RetiredDirectory));e!=nil{t.Fatal(e)}
 if e=os.Remove(path);e!=nil{t.Fatal(e)}
 if e=os.Remove(filepath.Join(broot,key+CorrelationVerificationSuffix));e!=nil{t.Fatal(e)}
 old,e:=OpenReadyCustodyV6(dir);if e!=nil{t.Fatal(e)}
 if e=old.EnableSoRRetirement(broot);e==nil{t.Fatal("B-only downgrade accepted")}
 s,e=OpenReadyCustodyV7Wireless(dir);if e!=nil{t.Fatal(e)}
 if e=s.EnableCorrelationRetirementCandidate(cfg);e!=nil{t.Fatal(e)}
 if ok,e:=RetiredComplete(dir,key);!ok||e!=nil{t.Fatal(ok,e)}
 if receipt,e:=s.Preserve(batch);e!=nil||!receipt.AlreadyPreserved{t.Fatal(receipt,e)}
 if _,e=os.Stat(filepath.Join(dir,key+".ndjson"));!errors.Is(e,os.ErrNotExist){t.Fatal("replay recreated payload",e)}
}
func TestCorrelationRetirementFreshRootAndCount(t *testing.T){
 dir:=correlationRoot(t);broot:=correlationRoot(t);croot:=correlationRoot(t)
 cfg:=CorrelationRetirementConfig{BRoot:broot,CRoot:croot,ContractSHA256:strings.Repeat("a",64)}
 s,e:=OpenReadyCustodyV7Wireless(dir);if e!=nil{t.Fatal(e)}
 if e=os.WriteFile(filepath.Join(dir,"legacy"),[]byte("old"),0600);e!=nil{t.Fatal(e)}
 if e=s.EnableCorrelationRetirementCandidate(cfg);e==nil{t.Fatal("nonempty root accepted")}
}
