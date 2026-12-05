package sensoringest

import(
 "errors"
 "os"
 "path/filepath"
 "testing"
)
func TestVerifiedRetirementReplay(t *testing.T){
 dir:=t.TempDir();if e:=os.Chmod(dir,0750);e!=nil{t.Fatal(e)}
 s,e:=OpenReadyCustodyV6(dir);if e!=nil{t.Fatal(e)}
 if e=s.EnableRetirement();e!=nil{t.Fatal(e)}
 b:=Batch{SensorID:"test",Stream:Conntrack,SchemaVersion:"1",BatchID:"batch-retire",Payload:[]byte("{\"record_type\":\"conntrack_event\",\"schema_version\":\"1\",\"observed_at\":\"2026-11-20T10:00:00Z\",\"event_type\":\"new\",\"original\":{},\"reply\":{},\"original_counters\":{},\"reply_counters\":{}}\n")}
 first,e:=s.Preserve(b);if e!=nil{t.Fatal(e)}
 key,e:=ReadyKey(b.SensorID,b.Stream,b.BatchID);if e!=nil{t.Fatal(e)}
 r,e:=ReadReadyReceipt(dir,key);if e!=nil{t.Fatal(e)}
 proof,e:=VerificationProof(r);if e!=nil{t.Fatal(e)}
 wrong:=append([]byte(nil),proof...);wrong[0]^=1
 if done,e:=s.RetireVerified(key,wrong);done||e==nil{t.Fatal("wrong proof retired custody")}
 if _,_,e=ReadReady(dir,key);e!=nil{t.Fatal("wrong proof removed evidence",e)}
 s.retireMu.RLock()
 done,e:=s.RetireVerified(key,proof);s.retireMu.RUnlock()
 if done||e!=nil{t.Fatal("active receiver not fenced",done,e)}
 before,e:=os.Stat(filepath.Join(dir,key+".receipt.json"));if e!=nil{t.Fatal(e)}
 if done,e=s.RetireVerified(key,proof);e!=nil||!done{t.Fatal(done,e)}
 after,e:=os.Stat(filepath.Join(dir,RetiredDirectory,key+".receipt.json"));if e!=nil{t.Fatal(e)}
 if !os.SameFile(before,after){t.Fatal("retirement copied the durable receipt instead of linking it")}
 if ok,e:=RetiredComplete(dir,key);e!=nil||!ok{t.Fatal(ok,e)}
 for _,suffix:=range []string{".ndjson",".ready.json",".receipt.json"}{if _,e=os.Stat(filepath.Join(dir,key+suffix));!errors.Is(e,os.ErrNotExist){t.Fatal("temporary file retained",suffix,e)}}
 s,e=OpenReadyCustodyV6(dir);if e!=nil{t.Fatal(e)}
 if e=s.EnableRetirement();e!=nil{t.Fatal(e)}
 replay,e:=s.Preserve(b);if e!=nil||!replay.AlreadyPreserved||replay.SHA256!=first.SHA256{t.Fatal(replay,e)}
 if ok,e:=RetiredComplete(dir,key);e!=nil||!ok{t.Fatal("replay recreated payload",ok,e)}
 b.Payload=[]byte("{\"record_type\":\"conntrack_event\",\"schema_version\":\"1\",\"observed_at\":\"2026-11-20T10:00:01Z\",\"event_type\":\"new\",\"original\":{},\"reply\":{},\"original_counters\":{},\"reply_counters\":{}}\n")
 if _,e=s.Preserve(b);!errors.Is(e,ErrBatchConflict){t.Fatal("conflicting replay",e)}
}
