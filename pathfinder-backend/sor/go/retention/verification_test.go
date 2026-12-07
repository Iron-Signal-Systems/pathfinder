package retention

import (
 "os"
 "testing"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
)

func TestVerifyRetiredBatch(t *testing.T){
 dir:=t.TempDir()
 if e:=os.Chmod(dir,0750);e!=nil{t.Fatal(e)}
 s,e:=sensoringest.OpenReadyCustodyV6(dir);if e!=nil{t.Fatal(e)}
 if e=s.EnableRetirement();e!=nil{t.Fatal(e)}
 b:=sensoringest.Batch{SensorID:"test",Stream:sensoringest.Conntrack,SchemaVersion:"1",BatchID:"retention-verify",Payload:[]byte("{\"record_type\":\"conntrack_event\",\"schema_version\":\"1\",\"observed_at\":\"2026-11-20T10:00:00Z\",\"event_type\":\"new\",\"original\":{},\"reply\":{},\"original_counters\":{},\"reply_counters\":{}}\n")}
 r,e:=s.Preserve(b);if e!=nil{t.Fatal(e)}
 pin:=BatchPin{SensorKey:b.SensorID,Stream:b.Stream,WireBatchID:b.BatchID,SchemaVersion:b.SchemaVersion,PayloadSHA256:r.SHA256,PayloadBytes:int64(len(b.Payload)),RecordCount:int64(r.RecordCount),IndexedRecords:int64(r.RecordCount)}
 if ok,e:=VerifyRetiredBatch(dir,pin);e!=nil||ok{t.Fatalf("unretired: %v %v",ok,e)}
 key,e:=sensoringest.ReadyKey(b.SensorID,b.Stream,b.BatchID);if e!=nil{t.Fatal(e)}
 receipt,e:=sensoringest.ReadReadyReceipt(dir,key);if e!=nil{t.Fatal(e)}
 proof,e:=sensoringest.VerificationProof(receipt);if e!=nil{t.Fatal(e)}
 if ok,e:=s.RetireVerified(key,proof);e!=nil||!ok{t.Fatal(ok,e)}
 if ok,e:=VerifyRetiredBatch(dir,pin);e!=nil||!ok{t.Fatalf("verified: %v %v",ok,e)}
 for _,mutate:=range []func(*BatchPin){
  func(p *BatchPin){p.PayloadBytes++},
  func(p *BatchPin){p.SchemaVersion="2"},
  func(p *BatchPin){p.RecordCount++;p.IndexedRecords++},
  func(p *BatchPin){p.IndexedRecords++},
 }{
  bad:=pin;mutate(&bad)
  if ok,e:=VerifyRetiredBatch(dir,bad);e==nil||ok{t.Fatalf("mismatched pin accepted: %v %v",ok,e)}
 }
 pin.IndexedRecords=0
 if ok,e:=VerifyRetiredBatch(dir,pin);e!=nil||ok{t.Fatalf("missing A completion: %v %v",ok,e)}
}
