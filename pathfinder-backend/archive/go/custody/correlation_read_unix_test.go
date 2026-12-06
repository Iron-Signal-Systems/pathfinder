//go:build freebsd || linux

package custody

import (
 "bytes"
 "context"
 "encoding/json"
 "os"
 "os/exec"
 "path/filepath"
 "strings"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
)

func TestCorrelationReadAfterRetirementAndFeedReclamation(t *testing.T){
 codec,e:=exec.LookPath("zstd");if e!=nil{t.Skip("zstd unavailable")}
 cold,ready,broot,completion,proofs,acks:=dir(t,"cold"),dir(t,"ready"),dir(t,"b"),dir(t,"completion"),dir(t,"proof"),dir(t,"acks")
 receiver,e:=sensoringest.OpenReadyCustodyV6(ready);if e!=nil{t.Fatal(e)}
 if e=receiver.EnableTieredRetirement(sensoringest.TieredRetirementConfig{BRoot:broot,CompletionRoot:completion,ArchiveProofRoot:proofs,CatalogAckRoot:acks});e!=nil{t.Fatal(e)}
 s,e:=Open(Config{Root:cold,ReadyRoot:ready,CompletionRoot:completion,ZstdPath:codec,MinFreeBytes:1});if e!=nil{t.Fatal(e)};defer s.Close()
 v,e:=OpenVerifier(VerifierConfig{ArchiveRoot:cold,ReadyRoot:ready,ProofRoot:proofs,ZstdPath:codec});if e!=nil{t.Fatal(e)}
 reader,e:=OpenCorrelationReader(cold,ready,codec);if e!=nil{t.Fatal(e)}
 if _,e=OpenCorrelationReader(cold,cold,codec);e==nil{t.Fatal("overlapping roots accepted")}
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 raw:=[]byte(`{"observed_at":"2026-12-05T10:45:25Z","schema_version":"1","record_type":"endpoint_identity_snapshot","endpoints":[]}`+"\n")
 batch:=sensoringest.Batch{SensorID:"sensor-a",Stream:sensoringest.Identity,SchemaVersion:"1",BatchID:"correlation-fixture",Payload:raw}
 if _,e=receiver.Preserve(batch);e!=nil{t.Fatal(e)}
 key,e:=sensoringest.ReadyKey(batch.SensorID,batch.Stream,batch.BatchID);if e!=nil{t.Fatal(e)}
 m,c,e:=s.ArchiveAndPublish(ctx,ready,key);if e!=nil{t.Fatal(e)}
 p,e:=v.VerifyPublished(ctx,completion,key);if e!=nil{t.Fatal(e)}
 cb,e:=json.Marshal(c);if e!=nil{t.Fatal(e)}
 pb,e:=json.Marshal(p);if e!=nil{t.Fatal(e)}
 pin:=CorrelationCandidate{DiscoveryID:1,Key:key,SensorID:batch.SensorID,Stream:batch.Stream,BatchID:batch.BatchID,SchemaVersion:batch.SchemaVersion,OriginalSHA256:m.Receipt.SHA256,OriginalBytes:int64(m.Receipt.PayloadBytes),Records:int64(m.Receipt.RecordCount),ReceiptSHA256:m.ReceiptSHA256,ManifestSHA256:c.ManifestSHA256,EncodedSHA256:m.EncodedSHA256,EncodedBytes:m.EncodedBytes,MembershipSHA256:p.MembershipSHA256,Locator:key[:2]+"/"+key+"/"+payloadName,CompletionSHA256:sha(cb),ProofSHA256:sha(pb)}
 var output bytes.Buffer
 if ok,e:=reader.Read(ctx,pin,&output);ok||e!=nil||output.Len()!=0{t.Fatal("unretired source accepted",ok,e)}
 // Test-only B and catalog authority; production cannot manufacture these.
 if e=sensoringest.PublishVerificationProof(broot,key,m.Receipt);e!=nil{t.Fatal(e)}
 b,e:=sensoringest.VerificationProof(m.Receipt);if e!=nil{t.Fatal(e)}
 if ok,e:=receiver.RetireVerified(key,b);ok||e!=nil{t.Fatal("retired without catalog",ok,e)}
 ack:=struct{
  Format string `json:"format"`
  Key string `json:"key"`
  ManifestSHA256 string `json:"manifest_sha256"`
  ProofSHA256 string `json:"proof_sha256"`
  MembershipSHA256 string `json:"membership_sha256"`
 }{"pathfinder-archive-catalog-registered-v1",key,pin.ManifestSHA256,pin.ProofSHA256,pin.MembershipSHA256}
 ab,e:=json.Marshal(ack);if e!=nil{t.Fatal(e)}
 ap:=filepath.Join(acks,key+".catalog-registered.json")
 if e=os.WriteFile(ap,ab,0440);e!=nil{t.Fatal(e)}
 if e=os.Chmod(ap,0440);e!=nil{t.Fatal(e)}
 if ok,e:=receiver.RetireVerified(key,b);!ok||e!=nil{t.Fatal("retire",ok,e)}
 for _,tc:=range []struct{root string;role sensoringest.FeedRole;count int}{{completion,sensoringest.WriterFeed,1},{proofs,sensoringest.ArchiveVerifierFeed,2},{acks,sensoringest.CatalogFeed,1}}{
  if n,e:=sensoringest.ReclaimTieredFeed(ctx,ready,tc.root,tc.role);e!=nil||n!=tc.count{t.Fatal(tc.role,n,e)}
 }
 if e=os.Remove(filepath.Join(broot,key+sensoringest.VerifiedSuffix));e!=nil{t.Fatal(e)}
 if ok,e:=reader.Read(ctx,pin,&output);!ok||e!=nil||!bytes.Equal(output.Bytes(),raw){t.Fatal("retired exact read",ok,e)}
 for _,mutate:=range []func(*CorrelationCandidate){
  func(p *CorrelationCandidate){p.Locator="../escape"},
  func(p *CorrelationCandidate){p.ProofSHA256=strings.Repeat("0",64)},
  func(p *CorrelationCandidate){p.CompletionSHA256=strings.Repeat("0",64)},
  func(p *CorrelationCandidate){p.MembershipSHA256=strings.Repeat("0",64)},
  func(p *CorrelationCandidate){p.ManifestSHA256=strings.Repeat("0",64)},
  func(p *CorrelationCandidate){p.ReceiptSHA256=strings.Repeat("0",64)},
  func(p *CorrelationCandidate){p.EncodedSHA256=strings.Repeat("0",64)},
  func(p *CorrelationCandidate){p.OriginalSHA256=strings.Repeat("0",64)},
 }{
  bad:=pin;mutate(&bad);output.Reset()
  if ok,e:=reader.Read(ctx,bad,&output);ok||e==nil||output.Len()!=0{t.Fatal("conflicting pin accepted",ok,e)}
 }
 payload:=filepath.Join(cold,pin.Locator)
 if e=os.Chmod(payload,0600);e!=nil{t.Fatal(e)}
 if e=os.WriteFile(payload,[]byte("damaged"),0600);e!=nil{t.Fatal(e)}
 if e=os.Chmod(payload,0440);e!=nil{t.Fatal(e)}
 output.Reset()
 if ok,e:=reader.Read(ctx,pin,&output);ok||e==nil{t.Fatal("damaged original accepted",ok,e)}
 if e=os.Remove(payload);e!=nil{t.Fatal(e)}
 if ok,e:=reader.Read(ctx,pin,&output);ok||e==nil{t.Fatal("missing original treated as pending",ok,e)}
}
