//go:build freebsd || linux

package custody

import (
 "context"
 "os"
 "os/exec"
 "path/filepath"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
)

func TestVerifiedHourlyMembership(t *testing.T){
 codec,e:=exec.LookPath("zstd");if e!=nil{t.Skip("zstd unavailable")}
 root,ready,feed,proofs:=dir(t,"cold"),dir(t,"ready"),dir(t,"feed"),dir(t,"proofs")
 s,e:=Open(Config{Root:root,ReadyRoot:ready,CompletionRoot:feed,ZstdPath:codec,MinFreeBytes:1});if e!=nil{t.Fatal(e)};defer s.Close()
 receiver,e:=sensoringest.OpenReadyCustodyV6(ready);if e!=nil{t.Fatal(e)}
 v,e:=OpenVerifier(VerifierConfig{ArchiveRoot:root,ReadyRoot:ready,ProofRoot:proofs,ZstdPath:codec});if e!=nil{t.Fatal(e)}
 edge:=time.Date(2026,12,30,1,0,0,0,time.UTC)
 var raw []byte
 for _,at:=range []time.Time{edge.Add(time.Nanosecond),edge.Add(-time.Nanosecond),edge.Add(-time.Second),edge.Add(2*time.Hour)}{
  o:=v5.New();o.SensorID="sensor-a";o.ObservedAt=at;o.Observed.Network.Protocol="tcp"
  b,e:=v6.Encode(o);if e!=nil{t.Fatal(e)}
  raw=append(raw,b...);raw=append(raw,'\n')
 }
 b:=sensoringest.Batch{SensorID:"sensor-a",Stream:sensoringest.Observations,SchemaVersion:"6",BatchID:"cross-hour",Payload:raw}
 if _,e=receiver.Preserve(b);e!=nil{t.Fatal(e)}
 key,e:=sensoringest.ReadyKey(b.SensorID,b.Stream,b.BatchID);if e!=nil{t.Fatal(e)}
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 if _,_,e=s.ArchiveAndPublish(ctx,ready,key);e!=nil{t.Fatal(e)}
 if _,e=ReadCatalogBundle(root,feed,proofs,key);e==nil{t.Fatal("unverified bundle accepted")}
 p,e:=v.VerifyPublished(ctx,feed,key);if e!=nil{t.Fatal(e)}
 bundle,e:=ReadCatalogBundle(root,feed,proofs,key);if e!=nil{t.Fatal(e)}
 want:=`[{"hour":"2026-12-30T00:00:00Z","records":2},{"hour":"2026-12-30T01:00:00Z","records":1},{"hour":"2026-12-30T03:00:00Z","records":1}]`
 if bundle.MembershipText!=want||p.MembershipSHA256!=sha([]byte(want)){t.Fatal("wrong hour assignment",bundle.MembershipText)}
 replay,e:=v.VerifyPublished(ctx,feed,key);if e!=nil||replay!=p{t.Fatal("verification replay",e)}
 path:=filepath.Join(proofs,key+MembershipSuffix)
 if e=os.Chmod(path,0600);e!=nil{t.Fatal(e)}
 if e=os.WriteFile(path,[]byte(`[{"hour":"2026-12-30T00:00:00Z","records":4}]`),0600);e!=nil{t.Fatal(e)}
 if e=os.Chmod(path,0440);e!=nil{t.Fatal(e)}
 if _,e=ReadCatalogBundle(root,feed,proofs,key);e==nil{t.Fatal("modified membership accepted")}
 if _,e=v.VerifyPublished(ctx,feed,key);e==nil{t.Fatal("conflicting membership overwritten")}
}
