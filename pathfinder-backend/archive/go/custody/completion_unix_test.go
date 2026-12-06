//go:build freebsd || linux

package custody

import (
 "bytes"
 "context"
 "errors"
 "os"
 "os/exec"
 "path/filepath"
 "strings"
 "testing"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
)

func TestCompletionRecoveryAndIndependentConsumption(t *testing.T){
 codec,e:=exec.LookPath("zstd");if e!=nil{t.Skip("zstd unavailable")}
 root,ready,feed,proofs:=dir(t,"cold"),dir(t,"ready"),dir(t,"feed"),dir(t,"proofs")
 cfg:=Config{Root:root,ReadyRoot:ready,CompletionRoot:feed,ZstdPath:codec,MinFreeBytes:1}
 s,e:=Open(cfg);if e!=nil{t.Fatal(e)};defer s.Close()
 receiver,e:=sensoringest.OpenReadyCustodyV6(ready);if e!=nil{t.Fatal(e)}
 raw:=[]byte(`{"observed_at":"2026-12-05T10:45:25Z","schema_version":"1","record_type":"endpoint_identity_snapshot","endpoints":[]}`+"\n")
 b:=sensoringest.Batch{SensorID:"sensor-a",Stream:sensoringest.Identity,SchemaVersion:"1",BatchID:"recovery-original",Payload:raw}
 if _,e=receiver.Preserve(b);e!=nil{t.Fatal(e)}
 key,e:=sensoringest.ReadyKey(b.SensorID,b.Stream,b.BatchID);if e!=nil{t.Fatal(e)}
 ctx:=context.Background()
 // Simulate interruption after cold archive commit and before feed commit.
 m,e:=s.Archive(ctx,ready,key);if e!=nil{t.Fatal(e)}
 v,e:=OpenVerifier(VerifierConfig{ArchiveRoot:root,ReadyRoot:ready,ProofRoot:proofs,ZstdPath:codec});if e!=nil{t.Fatal(e)}
 if _,e=v.VerifyPublished(ctx,feed,key);!errors.Is(e,os.ErrNotExist){t.Fatal("visible archive authorized without marker",e)}
 if e=s.Close();e!=nil{t.Fatal(e)}
 temp:=filepath.Join(feed,completionTemp+"crash")
 if e=os.WriteFile(temp,[]byte("partial"),0600);e!=nil{t.Fatal(e)}
 cfg.Level=5
 s,e=Open(cfg);if e!=nil{t.Fatal(e)};defer s.Close()
 if _,e=os.Stat(temp);!errors.Is(e,os.ErrNotExist){t.Fatal("abandoned marker not recovered",e)}
 got,c,e:=s.ArchiveAndPublish(ctx,ready,key);if e!=nil||got!=m{t.Fatal("archive recovery changed original",e)}
 digest,e:=ManifestDigest(m);if e!=nil||c.ManifestSHA256!=digest||got.Level!=8{t.Fatal("wrong marker",e)}
 path:=filepath.Join(feed,key+CompletionSuffix)
 before,e:=os.ReadFile(path);if e!=nil{t.Fatal(e)}
 _,again,e:=s.ArchiveAndPublish(ctx,ready,key);if e!=nil||again!=c{t.Fatal("exact retry",e)}
 after,e:=os.ReadFile(path);if e!=nil||!bytes.Equal(before,after){t.Fatal("marker replaced",e)}
 seen:=0
 if e=VisitCompletions(ctx,feed,func(x Completion)error{if x!=c{t.Fatal(x)};seen++;return nil});e!=nil||seen!=1{t.Fatal("discovery",seen,e)}
 p,e:=v.VerifyPublished(ctx,feed,key);if e!=nil||p.ManifestSHA256!=digest||p.Records!=1{t.Fatal("verify published",e)}
 if _,e=os.Stat(filepath.Join(ready,key+".ndjson"));e!=nil{t.Fatal("READY changed",e)}
 // An existing, different pin cannot be silently replaced.
 if e=os.Remove(path);e!=nil{t.Fatal(e)}
 conflict:=Completion{Format:CompletionFormat,Key:key,ManifestSHA256:strings.Repeat("0",64)}
 if e=publishCompletion(feed,conflict);e!=nil{t.Fatal(e)}
 if _,_,e=s.ArchiveAndPublish(ctx,ready,key);!errors.Is(e,ErrConflict){t.Fatal("conflicting publication accepted",e)}
 if _,e=v.VerifyPublished(ctx,feed,key);e==nil{t.Fatal("conflicting marker verified")}
}

func TestCompletionRootAndInvalidMarker(t *testing.T){
 codec,e:=exec.LookPath("zstd");if e!=nil{t.Skip("zstd unavailable")}
 root,ready,feed:=dir(t,"cold"),dir(t,"ready"),dir(t,"feed")
 if s,e:=Open(Config{Root:root,ReadyRoot:ready,CompletionRoot:root,ZstdPath:codec,MinFreeBytes:1});e==nil{s.Close();t.Fatal("overlapping roots accepted")}
 sentinel:=filepath.Join(ready,completionTemp+"sentinel")
 if e=os.WriteFile(sentinel,[]byte("must not remove"),0600);e!=nil{t.Fatal(e)}
 if s,e:=Open(Config{Root:root,ReadyRoot:ready,CompletionRoot:ready,ZstdPath:codec,MinFreeBytes:1});e==nil{s.Close();t.Fatal("READY overlaps feed at startup")}
 if _,e=os.Stat(sentinel);e!=nil{t.Fatal("unsafe recovery altered READY",e)}
 s,e:=Open(Config{Root:root,ReadyRoot:ready,CompletionRoot:feed,ZstdPath:codec,MinFreeBytes:1});if e!=nil{t.Fatal(e)};defer s.Close()
 other:=dir(t,"other-ready")
 if _,_,e=s.ArchiveAndPublish(context.Background(),other,strings.Repeat("0",64));!errors.Is(e,ErrConflict){t.Fatal("unpinned READY root accepted",e)}
 key:=strings.Repeat("1",64)
 p:=filepath.Join(feed,key+CompletionSuffix)
 if e=os.WriteFile(p,[]byte("{}"),0440);e!=nil{t.Fatal(e)}
 if e=os.Chmod(p,0440);e!=nil{t.Fatal(e)}
 if _,e=ReadCompletion(feed,key);e==nil{t.Fatal("invalid marker accepted")}
 if e=VisitCompletions(context.Background(),feed,func(Completion)error{t.Fatal("invalid marker delivered");return nil});e==nil{t.Fatal("invalid feed accepted")}
}
