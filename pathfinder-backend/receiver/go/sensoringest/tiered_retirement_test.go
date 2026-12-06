package sensoringest

import (
 "encoding/json"
 "context"
 "errors"
 "os"
 "path/filepath"
 "strings"
 "testing"
)

func TestTieredRetirementRequiresAllProofsAndSurvivesRestart(t *testing.T){
 parent:=t.TempDir()
 mk:=func(name string)string{p:=filepath.Join(parent,name);if e:=os.Mkdir(p,0750);e!=nil{t.Fatal(e)};return p}
 ready:=mk("ready")
 cfg:=TieredRetirementConfig{BRoot:mk("b"),CompletionRoot:mk("completion"),ArchiveProofRoot:mk("archive"),CatalogAckRoot:mk("catalog")}
 s,e:=OpenReadyCustodyV6(ready);if e!=nil{t.Fatal(e)}
 if e=s.EnableTieredRetirement(cfg);e!=nil{t.Fatal(e)}
 batch:=Batch{SensorID:"test",Stream:Identity,SchemaVersion:"1",BatchID:"tiered",Payload:[]byte(`{"observed_at":"2026-12-05T10:45:25Z","schema_version":"1","record_type":"endpoint_identity_snapshot","endpoints":[]}`+"\n")}
 if _,e=s.Preserve(batch);e!=nil{t.Fatal(e)}
 key,e:=ReadyKey(batch.SensorID,batch.Stream,batch.BatchID);if e!=nil{t.Fatal(e)}
 r,e:=ReadReadyReceipt(ready,key);if e!=nil{t.Fatal(e)}
 b,e:=VerificationProof(r);if e!=nil{t.Fatal(e)}
 if e=PublishVerificationProof(cfg.BRoot,key,r);e!=nil{t.Fatal(e)}
 if done,e:=s.RetireVerified(key,b);done||e!=nil{t.Fatal("B-only retirement",done,e)}
 put:=func(root,suffix string,v any)[]byte{data,e:=json.Marshal(v);if e!=nil{t.Fatal(e)};p:=filepath.Join(root,key+suffix);if e=os.WriteFile(p,data,0440);e!=nil{t.Fatal(e)};if e=os.Chmod(p,0440);e!=nil{t.Fatal(e)};return data}
 rb,e:=json.Marshal(r);if e!=nil{t.Fatal(e)}
 mh:=strings.Repeat("a",64)
 put(cfg.CompletionRoot,".archive-published.json",archiveCompletion{Format:"pathfinder-cold-writer-completion-v1",Key:key,ManifestSHA256:mh})
 p:=archiveProof{Format:"pathfinder-cold-readback-v2",Key:key,ReceiptSHA256:tieredSHA(rb),ManifestSHA256:mh,OriginalSHA256:r.SHA256,OriginalBytes:int64(r.PayloadBytes),Records:int64(r.RecordCount),EncodedSHA256:strings.Repeat("b",64),EncodedBytes:10,MembershipSHA256:tieredSHA([]byte("test membership"))}
 pb:=put(cfg.ArchiveProofRoot,".archive-verified.json",p)
 membershipPath:=filepath.Join(cfg.ArchiveProofRoot,key+".archive-membership.json")
 if e=os.WriteFile(membershipPath,[]byte("test membership"),0440);e!=nil{t.Fatal(e)}
 if e=os.Chmod(membershipPath,0440);e!=nil{t.Fatal(e)}
 if n,e:=ReclaimTieredFeed(context.Background(),ready,cfg.ArchiveProofRoot,ArchiveVerifierFeed);e!=nil||n!=0{t.Fatal("premature cleanup",n,e)}
 if done,e:=s.RetireVerified(key,b);done||e!=nil{t.Fatal("without catalog",done,e)}
 ack:=catalogAck{Format:"pathfinder-archive-catalog-registered-v1",Key:key,ManifestSHA256:mh,ProofSHA256:strings.Repeat("d",64),MembershipSHA256:p.MembershipSHA256}
 put(cfg.CatalogAckRoot,".catalog-registered.json",ack)
 if done,e:=s.RetireVerified(key,b);done||e==nil{t.Fatal("bad catalog proof accepted",done,e)}
 ackpath:=filepath.Join(cfg.CatalogAckRoot,key+".catalog-registered.json")
 if e=os.Remove(ackpath);e!=nil{t.Fatal(e)}
 // Simulate a prior interrupted B-only retirement. A legacy tombstone
 // is insufficient to recover/unlink the retained original.
 if e=os.Link(filepath.Join(ready,key+".receipt.json"),filepath.Join(ready,RetiredDirectory,key+".receipt.json"));e!=nil{t.Fatal(e)}
 restart,e:=OpenReadyCustodyV6(ready);if e!=nil{t.Fatal(e)}
 if e=restart.EnableRetirement();e==nil{t.Fatal("policy downgrade allowed")}
 restart,e=OpenReadyCustodyV6(ready);if e!=nil{t.Fatal(e)}
 if e=restart.EnableTieredRetirement(cfg);e==nil{t.Fatal("incomplete recovery accepted")}
 if _,e=os.Stat(filepath.Join(ready,key+".ndjson"));e!=nil{t.Fatal("original deleted",e)}
 ack.ProofSHA256=tieredSHA(pb)
 put(cfg.CatalogAckRoot,".catalog-registered.json",ack)
 restart,e=OpenReadyCustodyV6(ready);if e!=nil{t.Fatal(e)}
 if e=restart.EnableTieredRetirement(cfg);e!=nil{t.Fatal(e)}
 if ok,e:=RetiredComplete(ready,key);e!=nil||!ok{t.Fatal(ok,e)}
 if _,e=os.Stat(filepath.Join(ready,RetiredDirectory,key+TieredAuthorizationSuffix));e!=nil{t.Fatal("missing authorization",e)}
 if _,e=os.Stat(filepath.Join(ready,key+".ndjson"));!errors.Is(e,os.ErrNotExist){t.Fatal("payload retained",e)}
 // Crash after READY sync but before publishing the completion marker.
 marker:=filepath.Join(ready,RetiredDirectory,key+TieredCompletionSuffix)
 if e=os.Remove(marker);e!=nil{t.Fatal(e)}
 if ok,e:=RetiredComplete(ready,key);e!=nil||ok{t.Fatal("premature B checkpoint cleanup",ok,e)}
 if n,e:=ReclaimTieredFeed(context.Background(),ready,cfg.CompletionRoot,WriterFeed);e!=nil||n!=0{t.Fatal("premature writer cleanup",n,e)}
 if n,e:=restart.ReapVerified(cfg.BRoot);e!=nil||n!=1{t.Fatal("completion recovery",n,e)}
 if ok,e:=RetiredComplete(ready,key);e!=nil||!ok{t.Fatal("completion missing",ok,e)}
 // Model the power-loss window: completion has become visible but its
 // directory sync did not survive. The durable intent is still present.
 if e=restart.beginTieredRecovery(key,r);e!=nil{t.Fatal(e)}
 for _,tc:=range []struct{root string;role FeedRole;count int}{{cfg.CompletionRoot,WriterFeed,1},{cfg.ArchiveProofRoot,ArchiveVerifierFeed,2},{cfg.CatalogAckRoot,CatalogFeed,1}}{
  if n,e:=ReclaimTieredFeed(context.Background(),ready,tc.root,tc.role);e!=nil||n!=tc.count{t.Fatal(tc.role,n,e)}
  if n,e:=ReclaimTieredFeed(context.Background(),ready,tc.root,tc.role);e!=nil||n!=0{t.Fatal("cleanup replay",n,e)}
 }
 if ok,e:=RetiredComplete(ready,key);e!=nil||!ok{t.Fatal("retirement lost after cleanup",ok,e)}
 if e=os.Remove(filepath.Join(cfg.BRoot,key+VerifiedSuffix));e!=nil{t.Fatal(e)}
 if e=os.Remove(marker);e!=nil{t.Fatal(e)}
 if ok,e:=RetiredComplete(ready,key);e!=nil||ok{t.Fatal("missing marker considered complete",ok,e)}
 restart,e=OpenReadyCustodyV6(ready);if e!=nil{t.Fatal(e)}
 if e=restart.EnableTieredRetirement(cfg);e!=nil{t.Fatal("recover without external proofs",e)}
 if ok,e:=RetiredComplete(ready,key);e!=nil||!ok{t.Fatal("recovered completion missing",ok,e)}
 if _,e=os.Stat(filepath.Join(ready,tieredPendingPrefix+key));!errors.Is(e,os.ErrNotExist){t.Fatal("intent retained",e)}
 if result,e:=restart.Preserve(batch);e!=nil||!result.AlreadyPreserved{t.Fatal("lost ACK replay",e)}
}
