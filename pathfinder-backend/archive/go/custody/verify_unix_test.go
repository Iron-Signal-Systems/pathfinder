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
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
)

func TestIndependentVerifier(t *testing.T){
 codec,e:=exec.LookPath("zstd");if e!=nil{t.Skip("zstd unavailable")}
 root,ready,proofs:=dir(t,"cold"),dir(t,"ready"),dir(t,"proofs")
 s,e:=Open(Config{Root:root,ZstdPath:codec,MinFreeBytes:1});if e!=nil{t.Fatal(e)};defer s.Close()
 receiver,e:=sensoringest.OpenReadyCustodyV6(ready);if e!=nil{t.Fatal(e)}
 v,e:=OpenVerifier(VerifierConfig{ArchiveRoot:root,ReadyRoot:ready,ProofRoot:proofs,ZstdPath:codec});if e!=nil{t.Fatal(e)}
 o:=v5.New();o.SensorID="sensor-a";o.ObservedAt=time.Unix(1796390400,123456789).UTC();o.Observed.Network.Protocol="tcp"
 ob,e:=v6.Encode(o);if e!=nil{t.Fatal(e)}
 stamp:="\"observed_at\":\"2026-12-05T10:45:25Z\""
 cases:=[]struct{stream sensoringest.Stream;version string;raw []byte}{
  {sensoringest.Observations,"6",append(ob,'\n')},
  {sensoringest.Conntrack,"1",[]byte("{"+stamp+`,"schema_version":"1","record_type":"conntrack_event","event_type":"new","original":{},"reply":{},"original_counters":{},"reply_counters":{}}`+"\n")},
  {sensoringest.Identity,"1",[]byte("{"+stamp+`,"schema_version":"1","record_type":"endpoint_identity_snapshot","endpoints":[]}`+"\n")},
  {sensoringest.Health,"2",[]byte("{"+stamp+`,"schema_version":"2","record_type":"sensor_health","capture":{},"conntrack":{},"identity":{},"storage":{}}`+"\n")},
 }
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 for _,tc:=range cases{
  b:=sensoringest.Batch{SensorID:"sensor-a",Stream:tc.stream,SchemaVersion:tc.version,BatchID:"verify-original",Payload:tc.raw}
  if _,e=receiver.Preserve(b);e!=nil{t.Fatal(tc.stream,e)}
  key,e:=sensoringest.ReadyKey(b.SensorID,b.Stream,b.BatchID);if e!=nil{t.Fatal(e)}
  m,e:=s.Archive(ctx,ready,key);if e!=nil{t.Fatal(e)}
  digest,e:=ManifestDigest(m);if e!=nil{t.Fatal(e)}
  path:=filepath.Join(proofs,key+ProofSuffix)
  if _,e=v.Verify(ctx,key,strings.Repeat("0",64));e==nil{t.Fatal("unpinned manifest accepted")}
  if _,e=os.Stat(path);!errors.Is(e,os.ErrNotExist){t.Fatal("proof issued without pinned manifest",e)}
  p,e:=v.Verify(ctx,key,digest);if e!=nil{t.Fatal(tc.stream,e)}
  if p.OriginalSHA256!=m.Receipt.SHA256||p.ManifestSHA256!=digest||p.Records!=1{t.Fatal("wrong proof",p)}
  original,e:=os.ReadFile(path);if e!=nil{t.Fatal(e)}
  again,e:=v.Verify(ctx,key,digest);if e!=nil||again!=p{t.Fatal("replay",e)}
  after,e:=os.ReadFile(path);if e!=nil||!bytes.Equal(original,after){t.Fatal("proof changed",e)}
  if _,e=os.Stat(filepath.Join(ready,key+".ndjson"));e!=nil{t.Fatal("verifier changed READY",e)}
  // Previously published proof is not a shortcut past later corrupt data.
  archived:=filepath.Join(root,key[:2],key,payloadName)
  if e=os.Chmod(archived,0600);e!=nil{t.Fatal(e)}
  if e=os.WriteFile(archived,[]byte("corruption"),0600);e!=nil{t.Fatal(e)}
  if e=os.Chmod(archived,0440);e!=nil{t.Fatal(e)}
  if _,e=v.Verify(ctx,key,digest);e==nil{t.Fatal("corrupted archive accepted")}
 }
}

func TestVerifierRejectsInvalidWireAndOverlappingRoots(t *testing.T){
 codec,e:=exec.LookPath("zstd");if e!=nil{t.Skip("zstd unavailable")}
 root,ready,proofs:=dir(t,"cold"),dir(t,"ready"),dir(t,"proofs")
 s,e:=Open(Config{Root:root,ZstdPath:codec,MinFreeBytes:1});if e!=nil{t.Fatal(e)};defer s.Close()
 if _,e=OpenVerifier(VerifierConfig{ArchiveRoot:root,ReadyRoot:ready,ProofRoot:root,ZstdPath:codec});e==nil{t.Fatal("overlapping roots accepted")}
 v,e:=OpenVerifier(VerifierConfig{ArchiveRoot:root,ReadyRoot:ready,ProofRoot:proofs,ZstdPath:codec});if e!=nil{t.Fatal(e)}
 key:=fixture(t,ready,sensoringest.Observations,"invalid-wire",[]byte("{}\n"))
 m,e:=s.Archive(context.Background(),ready,key);if e!=nil{t.Fatal(e)}
 digest,e:=ManifestDigest(m);if e!=nil{t.Fatal(e)}
 if _,e=v.Verify(context.Background(),key,digest);e==nil{t.Fatal("matching hashes but invalid wire accepted")}
 if _,e=os.Stat(filepath.Join(proofs,key+ProofSuffix));!errors.Is(e,os.ErrNotExist){t.Fatal("invalid proof published",e)}
}
