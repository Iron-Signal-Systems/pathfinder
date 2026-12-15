package publisher

import(
 "bytes"
 "crypto/ed25519"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "os"
 "path/filepath"
 "syscall"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/projection"
)

const stateName="publisher.checkpoint"
const AckName="accepted.ack"
const maxStateBytes=8192

type Checkpoint struct{
 Version int
 Authority,Scope,Epoch,PublisherKeySHA256,AckKeySHA256 string
 Cursor projection.Cursor
 BatchID,SensorID,PayloadSHA256 string
 BatchRecords,AcceptedOrdinal int64
}
type Supervisor struct{
 Dir string
 Binding projection.Binding
 AckKey ed25519.PublicKey
}
func keyDigest(key []byte)string{h:=sha256.Sum256(key);return hex.EncodeToString(h[:])}
func(s Supervisor)initial()(Checkpoint,error){
 if len(s.Binding.PublicKey)!=ed25519.PublicKeySize||len(s.AckKey)!=ed25519.PublicKeySize||bytes.Equal(s.Binding.PublicKey,s.AckKey)||s.Binding.Authority==""||s.Binding.Scope==""||s.Binding.Epoch==""{return Checkpoint{},errors.New("invalid independent publisher and acknowledgment keys")}
 return Checkpoint{Version:1,Authority:s.Binding.Authority,Scope:s.Binding.Scope,Epoch:s.Binding.Epoch,PublisherKeySHA256:keyDigest(s.Binding.PublicKey),AckKeySHA256:keyDigest(s.AckKey),Cursor:projection.InitialCursor()},nil
}
func(s Supervisor)locked(fn func()error)error{
 if e:=safeDir(s.Dir);e!=nil{return e}
 path:=filepath.Join(s.Dir,"publisher.lock")
 f,e:=os.OpenFile(path,os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW,0600);if e!=nil{return e};defer f.Close()
 st,e:=f.Stat();if e!=nil||!st.Mode().IsRegular()||st.Mode().Perm()!=0600{return errors.New("unsafe publisher lock")}
 if e=syscall.Flock(int(f.Fd()),syscall.LOCK_EX|syscall.LOCK_NB);e!=nil{return e}
 defer syscall.Flock(int(f.Fd()),syscall.LOCK_UN)
 return fn()
}
func readSmall(path string,mode os.FileMode,max int64)([]byte,error){
 before,e:=os.Lstat(path);if e!=nil{return nil,e}
 if !before.Mode().IsRegular()||before.Mode().Perm()!=mode||before.Size()<1||before.Size()>max{return nil,errors.New("unsafe handoff metadata")}
 f,e:=os.Open(path);if e!=nil{return nil,e};defer f.Close()
 st,e:=f.Stat();if e!=nil||!os.SameFile(before,st){return nil,errors.New("handoff metadata replaced")}
 raw,e:=io.ReadAll(io.LimitReader(f,max+1));if e!=nil{return nil,e}
 after,e:=f.Stat();if e!=nil||int64(len(raw))!=before.Size()||after.Size()!=before.Size()||!after.ModTime().Equal(before.ModTime()){return nil,errors.New("handoff metadata changed")}
 return raw,nil
}
func replaceSmall(dir,name string,mode os.FileMode,raw []byte)error{
 f,e:=os.CreateTemp(dir,".handoff-");if e!=nil{return e}
 defer os.Remove(f.Name());defer f.Close()
 if e=f.Chmod(mode);e!=nil{return e}
 if _,e=f.Write(raw);e!=nil{return e}
 if e=f.Sync();e!=nil{return e}
 if e=f.Close();e!=nil{return e}
 if e=os.Rename(f.Name(),filepath.Join(dir,name));e!=nil{return e}
 return syncDir(dir)
}
func(s Supervisor)load()(Checkpoint,error){
 var c Checkpoint
 initial,e:=s.initial();if e!=nil{return c,e}
 raw,e:=readSmall(filepath.Join(s.Dir,stateName),0600,maxStateBytes);if e!=nil{return c,e}
 if e=json.Unmarshal(raw,&c);e!=nil{return c,e}
 canonical,e:=json.Marshal(c)
 if e!=nil||!bytes.Equal(canonical,raw)||c.Version!=1||c.Authority!=initial.Authority||c.Scope!=initial.Scope||c.Epoch!=initial.Epoch||c.PublisherKeySHA256!=initial.PublisherKeySHA256||c.AckKeySHA256!=initial.AckKeySHA256||c.Cursor.Sequence<0||!digestRE.MatchString(c.Cursor.SHA256)||(c.Cursor.Sequence==0)!=(c.Cursor==initial.Cursor){return Checkpoint{},errors.New("publisher checkpoint binding mismatch")}
 if c.Cursor.Sequence==0 {
  if c!=initial{return Checkpoint{},errors.New("invalid initial checkpoint")}
 }else if c.BatchID==""||c.SensorID==""||!digestRE.MatchString(c.PayloadSHA256)||c.AcceptedOrdinal<1||c.AcceptedOrdinal>c.BatchRecords{return Checkpoint{},errors.New("invalid publisher batch checkpoint")}
 return c,nil
}
func(s Supervisor)save(c Checkpoint)error{
 raw,e:=json.Marshal(c);if e!=nil{return e}
 return replaceSmall(s.Dir,stateName,0600,raw)
}
// Initialize is explicit and never overwrites an existing checkpoint. A
// missing checkpoint on a previously active binding requires owner recovery,
// not silent sequence reset.
func(s Supervisor)Initialize()error{return s.locked(func()error{
 c,e:=s.initial();if e!=nil{return e}
 if _,e=os.Lstat(filepath.Join(s.Dir,stateName));!errors.Is(e,os.ErrNotExist){if e==nil{return errors.New("checkpoint already exists")};return e}
 if _,e=os.Lstat(filepath.Join(s.Dir,PendingName));!errors.Is(e,os.ErrNotExist){if e==nil{return errors.New("pending window without checkpoint")};return e}
 return s.save(c)
})}
func(s Supervisor)Load()(c Checkpoint,e error){e=s.locked(func()error{var err error;c,err=s.load();return err});return}
func advance(c Checkpoint,v projection.Verified)(Checkpoint,bool,error){
 w:=v.Window
 cursor,replay,e:=v.Next(c.Cursor);if e!=nil{return c,false,e}
 end:=w.FirstOrdinal+int64(len(w.Records))-1
 if replay {
  if c.BatchID!=w.BatchID||c.SensorID!=w.SensorID||c.PayloadSHA256!=w.PayloadSHA256||c.BatchRecords!=w.BatchRecords||c.AcceptedOrdinal!=end{return c,false,errors.New("checkpoint replay batch mismatch")}
  return c,true,nil
 }
 if c.Cursor.Sequence>0&&c.AcceptedOrdinal<c.BatchRecords {
  if w.BatchID!=c.BatchID||w.SensorID!=c.SensorID||w.PayloadSHA256!=c.PayloadSHA256||w.BatchRecords!=c.BatchRecords||w.FirstOrdinal!=c.AcceptedOrdinal+1{return c,false,errors.New("unfinished original batch coverage")}
 }else if w.FirstOrdinal!=1||w.BatchID==c.BatchID{return c,false,errors.New("invalid next original batch")}
 c.Cursor=cursor;c.BatchID=w.BatchID;c.SensorID=w.SensorID;c.PayloadSHA256=w.PayloadSHA256;c.BatchRecords=w.BatchRecords;c.AcceptedOrdinal=end
 return c,false,nil
}
// Stage verifies sequence and current batch coverage before publishing. The
// cursor is not advanced here, even if a window has been durably staged.
func(s Supervisor)Stage(raw []byte)error{return s.locked(func()error{
 c,e:=s.load();if e!=nil{return e}
 v,e:=projection.Verify(raw,s.Binding);if e!=nil{return e}
 _,replay,e:=advance(c,v);if e!=nil{return e};if replay{return errors.New("window already checkpointed")}
 return Publish(s.Dir,raw)
})}
// Acknowledge is the only path that retires the pending file. Commit the
// checkpoint and fsync its directory BEFORE unlink; a crash between those
// operations is recovered as an exact replay of the committed checkpoint.
func(s Supervisor)Acknowledge(rawAck []byte)error{return s.locked(func()error{
 c,e:=s.load();if e!=nil{return e}
 raw,e:=ReadPending(s.Dir);if e!=nil{return e}
 v,e:=projection.Verify(raw,s.Binding);if e!=nil{return e}
 if e=projection.VerifyAck(rawAck,s.AckKey,v);e!=nil{return e}
 next,replay,e:=advance(c,v);if e!=nil{return e}
 if !replay{if e=s.save(next);e!=nil{return e}}
 // Repeat directory barrier on restart even if rename already succeeded.
 if e=syncDir(s.Dir);e!=nil{return e}
 if e=os.Remove(filepath.Join(s.Dir,PendingName));e!=nil{return e}
 return syncDir(s.Dir)
})}
// The acknowledgment directory is OPTIC-owned, publisher read-only. A
// single latest ack may be replaced only by the trusted intake supervisor.
func PublishAck(dir string,raw []byte)error{
 if e:=safeDir(dir);e!=nil{return e}
 if len(raw)<1||len(raw)>projection.MaxAckBytes{return errors.New("invalid acknowledgment size")}
 return replaceSmall(dir,AckName,0440,raw)
}
func ReadAck(dir string)([]byte,error){
 if e:=safeDir(dir);e!=nil{return nil,e}
 return readSmall(filepath.Join(dir,AckName),0440,projection.MaxAckBytes)
}
