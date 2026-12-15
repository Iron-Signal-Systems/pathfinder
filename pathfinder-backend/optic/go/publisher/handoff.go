package publisher

import(
 "bytes"
 "errors"
 "io"
 "os"
 "path/filepath"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/projection"
)

// One immutable in-flight window per separately provisioned binding. The
// publisher owns this directory; OPTIC receives a read-only mount. No
// unbounded spool or automatic deletion, and no C1 dependency.
const PendingName="pending.projection"
func safeDir(dir string)error{
 if !filepath.IsAbs(dir)||filepath.Clean(dir)!=dir||dir=="/"{return errors.New("invalid projection handoff directory")}
 resolved,e:=filepath.EvalSymlinks(dir);if e!=nil||resolved!=dir{return errors.New("untrusted projection handoff directory")}
 st,e:=os.Lstat(dir);if e!=nil||!st.IsDir()||st.Mode().Perm()&0022!=0{return errors.New("unsafe projection handoff directory")}
 return nil
}
func syncDir(dir string)error{f,e:=os.Open(dir);if e!=nil{return e};defer f.Close();return f.Sync()}
func ReadPending(dir string)([]byte,error){
 if e:=safeDir(dir);e!=nil{return nil,e}
 path:=filepath.Join(dir,PendingName)
 before,e:=os.Lstat(path);if e!=nil{return nil,e}
 if !before.Mode().IsRegular()||before.Mode().Perm()!=0440||before.Size()<1||before.Size()>projection.MaxBytes{return nil,errors.New("unsafe pending projection")}
 f,e:=os.Open(path);if e!=nil{return nil,e};defer f.Close()
 st,e:=f.Stat();if e!=nil||!os.SameFile(before,st){return nil,errors.New("pending projection replaced")}
 data,e:=io.ReadAll(io.LimitReader(f,projection.MaxBytes+1));if e!=nil{return nil,e}
 after,e:=f.Stat();if e!=nil||int64(len(data))!=before.Size()||after.Size()!=before.Size()||!after.ModTime().Equal(before.ModTime()){return nil,errors.New("pending projection changed")}
 return data,nil
}
// Publish never overwrites a pending window. Exact retries are idempotent.
// A trusted publisher supervisor must serialize calls and reconcile any
// acknowledged pending window before starting the next original window.
func Publish(dir string,data []byte)error{
 if e:=safeDir(dir);e!=nil{return e}
 if len(data)<1||len(data)>projection.MaxBytes{return errors.New("invalid pending projection bounds")}
 if prior,e:=ReadPending(dir);e==nil{if !bytes.Equal(prior,data){return errors.New("previous projection still pending")};return syncDir(dir)}else if !errors.Is(e,os.ErrNotExist){return e}
 f,e:=os.CreateTemp(dir,".projection-");if e!=nil{return e}
 defer os.Remove(f.Name());defer f.Close()
 if e=f.Chmod(0440);e!=nil{return e}
 if _,e=f.Write(data);e!=nil{return e}
 if e=f.Sync();e!=nil{return e}
 if e=f.Close();e!=nil{return e}
 if e=os.Link(f.Name(),filepath.Join(dir,PendingName));e!=nil{
  if !errors.Is(e,os.ErrExist){return e}
  prior,x:=ReadPending(dir);if x!=nil||!bytes.Equal(prior,data){return errors.New("conflicting pending projection")}
 }
 return syncDir(dir)
}
