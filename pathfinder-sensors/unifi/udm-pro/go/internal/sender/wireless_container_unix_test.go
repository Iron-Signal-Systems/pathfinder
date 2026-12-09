//go:build linux || freebsd || darwin

package sender

import(
 "bytes"
 "crypto/sha256"
 "encoding/hex"
 "io"
 "path/filepath"
 "testing"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
)
func TestWirelessContainerAdmission(t *testing.T){
 base,err:=filepath.EvalSymlinks(t.TempDir());if err!=nil{t.Fatal(err)}
 root:=filepath.Join(base,"pool")
 raw,e:=w.Encode(canonicalWiFi());if e!=nil{t.Fatal(e)};raw=append(raw,'\n');h:=sha256.Sum256(raw);sum:=hex.EncodeToString(h[:])
 d:=bulk.Descriptor{SensorID:"pi-zero2",Stream:"wifi",SchemaVersion:"1",BatchID:"radio-1",PayloadSHA256:sum,PayloadBytes:len(raw),RecordCount:1,Encoding:"identity",EncodedSHA256:sum,EncodedBytes:len(raw)}
 m:=bulk.Manifest{Members:[]bulk.Descriptor{d}}
 open:=func(bulk.Descriptor)(io.ReadCloser,error){return io.NopCloser(bytes.NewReader(raw)),nil}
 p,err:=OpenVersionedContainerPool(root,32<<20,8<<20,nil,"pi-zero2",CandidateObservationVersion);if err!=nil{t.Fatal(err)}
 if _,err=p.Publish(m,open);err==nil{t.Fatal("wireless admitted without gate")}
 if err=p.Close();err!=nil{t.Fatal(err)}
 p,err=OpenVersionedContainerPool(root,32<<20,8<<20,nil,"pi-zero2",CandidateObservationVersion,true);if err!=nil{t.Fatal(err)}
 if _,err=p.Publish(m,open);err!=nil{t.Fatal(err)}
 if err=p.Close();err!=nil{t.Fatal(err)}
 if p,err=OpenVersionedContainerPool(root,32<<20,8<<20,nil,"pi-zero2",CandidateObservationVersion);err==nil{p.Close();t.Fatal("wireless recovery admitted without gate")}
 p,err=OpenVersionedContainerPool(root,32<<20,8<<20,nil,"pi-zero2",CandidateObservationVersion,true);if err!=nil{t.Fatal(err)}
 defer p.Close()
 pending,err:=p.PendingContainers();if err!=nil||len(pending)!=1{t.Fatal(pending,err)}
 bad:=containerTestResponse(pending[0]);bad.Receipts[0].RecordCount++
 if err=p.Settle(pending[0],bad);err==nil{t.Fatal("invalid receiver receipt accepted")}
 if err=p.Settle(pending[0],containerTestResponse(pending[0]));err!=nil{t.Fatal(err)}
 if pending,err=p.PendingContainers();err!=nil||len(pending)!=0{t.Fatal(pending,err)}
}
