package sensoringest

import(
 "encoding/json"
 "errors"
 "os"
 "path/filepath"
 "strings"
 "testing"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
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
 c,e:=NewCorrelationCompletion(r,cfg.ContractSHA256,CorrelationDisposition{IndividualRecords:1});if e!=nil{t.Fatal(e)}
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
 if _,_,ok,x:=ReadCorrelationRetired(dir,key,cfg.ContractSHA256);x!=nil||ok{t.Fatal("early retirement marker",ok,x)}
 if e=PublishCorrelationCompletion(croot,r,cfg.ContractSHA256,CorrelationDisposition{IndividualRecords:1});e!=nil{t.Fatal(e)}
 if e=PublishCorrelationCompletion(croot,r,cfg.ContractSHA256,CorrelationDisposition{IndividualRecords:1});e!=nil{t.Fatal("idempotent publication",e)}
 if got,e:=ReadCorrelationCompletion(croot,key,r,cfg.ContractSHA256);e!=nil||got!=c{t.Fatal(got,e)}
 if e=PublishCorrelationCompletion(croot,r,cfg.ContractSHA256,CorrelationDisposition{ExpiredRecords:1});e==nil{t.Fatal("conflicting publication accepted")}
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
 if rr,cc,ok,x:=ReadCorrelationRetired(dir,key,cfg.ContractSHA256);x!=nil||!ok||rr!=r||cc!=c{t.Fatal("final retirement marker",rr,cc,ok,x)}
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

func TestTerminalCorrelationDisposition(t *testing.T){
 contract:=strings.Repeat("a",64)
 r:=ReadyReceipt{Format:ReadyFormat,CustodyReceipt:CustodyReceipt{SensorID:"test",Stream:"wifi",BatchID:"terminal",SHA256:strings.Repeat("b",64),RecordCount:3},SchemaVersion:"1",PayloadBytes:100}
 valid:=CorrelationDisposition{SummarizedRecords:1,IndividualRecords:1,ExpiredRecords:1,SourceReports:140,RetainedReports:40,ExpiredReports:100}
 if _,e:=NewCorrelationCompletion(r,contract,valid);e!=nil{t.Fatal(e)}
 for _,d:=range []CorrelationDisposition{
  {SummarizedRecords:1,IndividualRecords:1,SourceReports:140,RetainedReports:40,ExpiredReports:100},
  {SummarizedRecords:1,IndividualRecords:1,ExpiredRecords:1,SourceReports:140,RetainedReports:41,ExpiredReports:100},
  {ExpiredRecords:3,SourceReports:140,RetainedReports:1,ExpiredReports:139},
  {SummarizedRecords:3,SourceReports:140,RetainedReports:139,ExpiredReports:1},
  {ExpiredRecords:-1,IndividualRecords:4,SourceReports:140,RetainedReports:140},
 }{if _,e:=NewCorrelationCompletion(r,contract,d);e==nil{t.Fatal("invalid disposition",d)}}
 r.Stream=Observations;r.SchemaVersion="7"
 if _,e:=NewCorrelationCompletion(r,contract,valid);e==nil{t.Fatal("wireless coverage on wired original")}
 if _,e:=NewCorrelationCompletion(r,contract,CorrelationDisposition{SummarizedRecords:1,IndividualRecords:1,ExpiredRecords:1});e!=nil{t.Fatal(e)}
 if _,e:=NewCorrelationCompletion(r,contract,CorrelationDisposition{ExpiredRecords:3});e!=nil{t.Fatal(e)}
}

func TestCorrelationRetirementStreamingMemberLimits(t *testing.T) {
 contract:=strings.Repeat("a",64)
 for _,tc:=range []struct{name string; records,bytes int; valid bool}{
  {"above-buffer-records",MaxBatchRecords+1,MaxBatchBytes,true},
  {"above-buffer-bytes",MaxBatchRecords,MaxBatchBytes+1,true},
  {"streaming-limit",bulk.MaxMemberRecords,bulk.MaxMemberBytes,true},
  {"too-many-records",bulk.MaxMemberRecords+1,bulk.MaxMemberBytes,false},
  {"too-many-bytes",bulk.MaxMemberRecords,bulk.MaxMemberBytes+1,false},
 }{
  t.Run(tc.name,func(t *testing.T){
   r:=ReadyReceipt{Format:ReadyFormat,CustodyReceipt:CustodyReceipt{SensorID:"test",Stream:Observations,BatchID:"streaming-original",SHA256:strings.Repeat("b",64),RecordCount:tc.records},SchemaVersion:"7",PayloadBytes:tc.bytes}
   d:=CorrelationDisposition{IndividualRecords:int64(tc.records)}
   key,e:=ReadyKey(r.SensorID,r.Stream,r.BatchID);if e!=nil{t.Fatal(e)}
   root:=correlationRoot(t)
   c,e:=NewCorrelationCompletion(r,contract,d)
   if !tc.valid{if !errors.Is(e,ErrInvalidBatch){t.Fatalf("out-of-envelope accepted: %v",e)};if e=PublishCorrelationCompletion(root,r,contract,d);!errors.Is(e,ErrInvalidBatch){t.Fatal(e)};return}
   if e!=nil{t.Fatal(e)}
   if e=PublishCorrelationCompletion(root,r,contract,d);e!=nil{t.Fatal(e)}
   got,e:=ReadCorrelationCompletion(root,key,r,contract);if e!=nil||got!=c{t.Fatal(got,e)}
  })
 }
}
