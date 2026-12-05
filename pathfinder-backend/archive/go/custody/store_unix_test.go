//go:build freebsd || linux

package custody

import (
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/json"
 "errors"
 "fmt"
 "os"
 "os/exec"
 "path/filepath"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
)

func dir(t *testing.T,name string)string{
 t.Helper()
 p:=filepath.Join(t.TempDir(),name)
 if e:=os.Mkdir(p,0750);e!=nil{t.Fatal(e)}
 return p
}
func fixture(t *testing.T,ready string,stream sensoringest.Stream,batch string,raw []byte)string{
 t.Helper()
 k,e:=sensoringest.ReadyKey("test-sensor",stream,batch);if e!=nil{t.Fatal(e)}
 r:=sensoringest.ReadyReceipt{Format:sensoringest.ReadyFormat,CustodyReceipt:sensoringest.CustodyReceipt{SensorID:"test-sensor",Stream:stream,BatchID:batch,SHA256:fmt.Sprintf("%x",sha256.Sum256(raw)),RecordCount:bytes.Count(raw,[]byte{'\n'})},SchemaVersion:"test-fixture",PayloadBytes:len(raw),PreservedAt:time.Date(2026,12,5,0,0,0,0,time.UTC)}
 b,e:=json.Marshal(r);if e!=nil{t.Fatal(e)}
 for path,data:=range map[string][]byte{k+".ready.json":b,k+".ndjson":raw}{
  path=filepath.Join(ready,path)
  if e=os.WriteFile(path,data,0440);e!=nil{t.Fatal(e)}
  if e=os.Chmod(path,0440);e!=nil{t.Fatal(e)}
 }
 return k
}
func TestArchivePublicationReplayAndRecovery(t *testing.T){
 codec,e:=exec.LookPath("zstd");if e!=nil{t.Skip("zstd unavailable")}
 root,ready:=dir(t,"cold"),dir(t,"ready")
 cfg:=Config{Root:root,ZstdPath:codec,MinFreeBytes:1}
 s,e:=Open(cfg);if e!=nil{t.Fatal(e)}
 defer s.Close()
 if other,e:=Open(cfg);e==nil{other.Close();t.Fatal("second writer opened")}
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 raw:=bytes.Repeat([]byte("{\"fixture\":true}\n"),100)
 var first Manifest
 for _,stream:=range []sensoringest.Stream{sensoringest.Observations,sensoringest.Conntrack,sensoringest.Identity,sensoringest.Health}{
  key:=fixture(t,ready,stream,"original",raw)
  m,e:=s.Archive(ctx,ready,key);if e!=nil{t.Fatal(e)}
  if m.Level!=8||m.Receipt.RecordCount!=100||m.Receipt.SHA256!=fmt.Sprintf("%x",sha256.Sum256(raw)){t.Fatal("wrong manifest",m)}
  replay,e:=s.Archive(ctx,ready,key);if e!=nil||replay!=m{t.Fatal("replay",e)}
  if stream==sensoringest.Observations{first=m}
 }
 if e=s.Close();e!=nil{t.Fatal(e)}
 pending:=filepath.Join(root,".staging",".pending-crash")
 if e=os.Mkdir(pending,0700);e!=nil{t.Fatal(e)}
 if e=os.WriteFile(filepath.Join(pending,payloadName),[]byte("partial"),0440);e!=nil{t.Fatal(e)}
 cfg.Level=5
 s,e=Open(cfg);if e!=nil{t.Fatal(e)}
 defer s.Close()
 if _,e=os.Stat(pending);!errors.Is(e,os.ErrNotExist){t.Fatal("staging not recovered",e)}
 m,e:=s.Archive(ctx,ready,first.Key);if e!=nil||m!=first{t.Fatal("changed prior archive",e)}
 newKey:=fixture(t,ready,sensoringest.Observations,"new-original",raw)
 m,e=s.Archive(ctx,ready,newKey);if e!=nil||m.Level!=5{t.Fatal("configured level not used",e)}
 // Corruption must not cause replacement.
 archive:=filepath.Join(root,first.Key[:2],first.Key,payloadName)
 if e=os.Chmod(archive,0600);e!=nil{t.Fatal(e)}
 if e=os.WriteFile(archive,[]byte("corrupt"),0600);e!=nil{t.Fatal(e)}
 if e=os.Chmod(archive,0440);e!=nil{t.Fatal(e)}
 if _,e=s.Archive(ctx,ready,first.Key);e==nil{t.Fatal("corrupt existing accepted")}
 b,e:=os.ReadFile(archive);if e!=nil||string(b)!="corrupt"{t.Fatal("corrupt object overwritten",e)}
}
func TestArchiveCapacityAndSourceMismatch(t *testing.T){
 codec,e:=exec.LookPath("zstd");if e!=nil{t.Skip("zstd unavailable")}
 root,ready:=dir(t,"cold"),dir(t,"ready")
 cfg:=Config{Root:root,ZstdPath:codec,MinFreeBytes:^uint64(0)}
 s,e:=Open(cfg);if e!=nil{t.Fatal(e)}
 defer s.Close()
 key:=fixture(t,ready,sensoringest.Observations,"test",[]byte("{}\n"))
 if _,e=s.Archive(context.Background(),ready,key);!errors.Is(e,ErrCapacity){t.Fatal("capacity gate",e)}
 s.Close()
 cfg.MinFreeBytes=1
 s,e=Open(cfg);if e!=nil{t.Fatal(e)}
 defer s.Close()
 path:=filepath.Join(ready,key+".ndjson")
 if e=os.Chmod(path,0600);e!=nil{t.Fatal(e)}
 if e=os.WriteFile(path,[]byte("[]\n"),0600);e!=nil{t.Fatal(e)}
 if e=os.Chmod(path,0440);e!=nil{t.Fatal(e)}
 if _,e=s.Archive(context.Background(),ready,key);e==nil{t.Fatal("source digest mismatch accepted")}
 if _,e=os.Lstat(filepath.Join(root,key[:2],key));!errors.Is(e,os.ErrNotExist){t.Fatal("invalid archive published",e)}
 entries,e:=os.ReadDir(filepath.Join(root,".staging"));if e!=nil||len(entries)!=0{t.Fatal("staging leak",e)}
}
