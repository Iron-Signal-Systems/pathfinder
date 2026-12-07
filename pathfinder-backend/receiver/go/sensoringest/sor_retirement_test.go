package sensoringest

import (
 "errors"
 "os"
 "path/filepath"
 "testing"
)

func TestSoRRetirementTransition(t *testing.T){
 parent:=t.TempDir()
 mk:=func(name string)string{p:=filepath.Join(parent,name);if e:=os.Mkdir(p,0750);e!=nil{t.Fatal(e)};return p}
 ready:=mk("ready")
 cfg:=TieredRetirementConfig{BRoot:mk("b"),CompletionRoot:mk("completion"),ArchiveProofRoot:mk("archive"),CatalogAckRoot:mk("catalog")}
 open:=func()*ReadyCustody{s,e:=OpenReadyCustodyV6(ready);if e!=nil{t.Fatal(e)};return s}
 s:=open()
 if e:=s.EnableTieredRetirement(cfg);e!=nil{t.Fatal(e)}
 b:=Batch{SensorID:"test",Stream:Identity,SchemaVersion:"1",BatchID:"sor-transition",Payload:[]byte(`{"observed_at":"2026-12-05T10:45:25Z","schema_version":"1","record_type":"endpoint_identity_snapshot","endpoints":[]}`+"\n")}
 if _,e:=s.Preserve(b);e!=nil{t.Fatal(e)}
 key,e:=ReadyKey(b.SensorID,b.Stream,b.BatchID);if e!=nil{t.Fatal(e)}
 receipt,e:=ReadReadyReceipt(ready,key);if e!=nil{t.Fatal(e)}
 if e=PublishVerificationProof(cfg.BRoot,key,receipt);e!=nil{t.Fatal(e)}
 proof,e:=VerificationProof(receipt);if e!=nil{t.Fatal(e)}
 if done,e:=s.RetireVerified(key,proof);e!=nil||done{t.Fatalf("old policy bypassed: %v %v",done,e)}
 pending:=filepath.Join(ready,tieredPendingPrefix+key)
 if e=os.WriteFile(pending,[]byte("fixture"),0440);e!=nil{t.Fatal(e)}
 if e=open().EnableSoRRetirement(cfg.BRoot);e==nil{t.Fatal("unfinished tiered retirement accepted")}
 if _,e=os.Stat(filepath.Join(ready,SoRPolicyFile));!errors.Is(e,os.ErrNotExist){t.Fatal("policy changed despite refusal",e)}
 if e=os.Remove(pending);e!=nil{t.Fatal(e)}
 s=open()
 if e=s.EnableSoRRetirement(cfg.BRoot);e!=nil{t.Fatal(e)}
 if n,e:=s.ReapVerified(cfg.BRoot);e!=nil||n!=1{t.Fatal(n,e)}
 if ok,e:=RetiredComplete(ready,key);e!=nil||!ok{t.Fatal(ok,e)}
 if _,e=os.Stat(filepath.Join(ready,TieredPolicyFile));e!=nil{t.Fatal("old policy metadata lost",e)}
 if _,e=os.Stat(filepath.Join(ready,key+".ndjson"));!errors.Is(e,os.ErrNotExist){t.Fatal("payload retained",e)}
 if e=open().EnableTieredRetirement(cfg);e==nil{t.Fatal("archive policy reactivation accepted")}
 if e=open().EnableRetirement();e==nil{t.Fatal("implicit mode change accepted")}
 s=open();if e=s.EnableSoRRetirement(cfg.BRoot);e!=nil{t.Fatal(e)}
 if r,e:=s.Preserve(b);e!=nil||!r.AlreadyPreserved{t.Fatal(r,e)}
}
