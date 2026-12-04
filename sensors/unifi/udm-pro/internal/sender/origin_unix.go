//go:build linux || freebsd || darwin

package sender

import (
 "crypto/rand"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "math"
 "os"
 "path/filepath"
 "strconv"
 "strings"
 "syscall"
)

// originState is one constant-size producer replay fence. An allocated ID
// is never issued again. Closed advances only after the active artifact's
// unlink is durable, or exclusive restart recovery proves it absent.
// Released artifacts remain independently replayable until handoff removes
// them. The random epoch isolates independent lane incarnations.
type originState struct{
 Format string
 Sensor,Stream,Version string
 ActiveRoot string
 Device,Inode uint64
 Epoch string
 Allocated,Closed uint64
}
const originName=".origin-state"
func originIdentity(root string)(uint64,uint64,error){
 info,err:=os.Lstat(root);if err!=nil{return 0,0,err}
 st,ok:=info.Sys().(*syscall.Stat_t)
 if !ok||!info.IsDir()||info.Mode().Perm()&0077!=0{return 0,0,errors.New("sender: invalid origin root")}
 return uint64(st.Dev),uint64(st.Ino),nil
}
func(s *ReleaseSpool) readOrigin()(originState,error){
 var o originState
 b,err:=readBounded(filepath.Join(s.root,originName),poolMetaLimit);if err!=nil{return o,err}
 if err=strictJSON(b,&o);err!=nil{return o,err}
 if o.Format!="pathfinder-producer-origin/1"||o.Sensor!=s.sensor||o.Stream!=s.stream||o.Version!=s.version||
 len(o.Epoch)!=16||!isHexID(o.Epoch)||o.Closed>o.Allocated||!filepath.IsAbs(o.ActiveRoot)||overlaps(o.ActiveRoot,s.root){
  return o,ErrConflict
 }
 return o,nil
}
func(o originState) id()string{return fmt.Sprintf("%s%016x",o.Epoch,o.Allocated)}
func(o originState) sequence(id string)(uint64,bool){
 if len(id)!=32||!strings.HasPrefix(id,o.Epoch)||!isHexID(id){return 0,false}
 n,err:=strconv.ParseUint(id[16:],16,64)
 return n,err==nil&&n>0
}
func(o originState) verifyRoot(root string)error{
 if o.ActiveRoot!=root{return ErrConflict}
 dev,ino,err:=originIdentity(root);if err!=nil{return err}
 if dev!=o.Device||ino!=o.Inode{return ErrConflict}
 return nil
}
// writeOrigin replaces only the lane's own state under its release lock.
// The state has a constant size bound and never stores source records.
func(s *ReleaseSpool) writeOrigin(o originState)error{
 raw,err:=json.Marshal(o);if err!=nil{return err}
 if len(raw)>poolMetaLimit{return errors.New("sender: oversized origin state")}
 return s.budget.write(s.root,uint64(len(raw)),true,func()error{
  f,err:=os.CreateTemp(s.root,".pending-origin-");if err!=nil{return err}
  defer os.Remove(f.Name())
  n,err:=f.Write(raw);if err==nil&&n!=len(raw){err=io.ErrShortWrite}
  if err==nil{err=f.Sync()}
  if err=errors.Join(err,f.Close());err!=nil{return err}
  if err=os.Rename(f.Name(),filepath.Join(s.root,originName));err!=nil{return err}
  return (&Pool{root:s.root}).syncDir()
 })
}
// initOrigin is called only with the exclusive active writer lock held.
// Do not retrofit a legacy/nonempty lane: its arbitrary IDs may be replayed.
func(w *ActiveWriter) initOrigin()error{
 s:=w.spool
 lock,err:=s.lock(".release-lock",false);if err!=nil{return err};defer lock.Close()
 o,err:=s.readOrigin()
 if !w.cfg.ManagedReceipts{
  if errors.Is(err,os.ErrNotExist){return nil}
  if err!=nil{return err}
  return errors.New("sender: managed origin requires managed writer")
 }
 if err==nil{return o.verifyRoot(w.cfg.Root)}
 if !errors.Is(err,os.ErrNotExist){return err}
 keys,used,err:=s.keysAndUsed();if err!=nil{return err}
 if len(keys)!=0||used!=0{return errors.New("sender: managed origin requires fresh release lane")}
 entries,err:=os.ReadDir(w.cfg.Root);if err!=nil{return err}
 for _,e:=range entries{
  if e.Name()!=".writer-lock"&&e.Name()!=".lane"{return errors.New("sender: managed origin requires fresh active lane")}
 }
 dev,ino,err:=originIdentity(w.cfg.Root);if err!=nil{return err}
 var epoch [8]byte
 if _,err=rand.Read(epoch[:]);err!=nil{return err}
 o=originState{Format:"pathfinder-producer-origin/1",Sensor:s.sensor,Stream:s.stream,Version:s.version,
 ActiveRoot:w.cfg.Root,Device:dev,Inode:ino,Epoch:hex.EncodeToString(epoch[:])}
 return s.writeOrigin(o)
}
func(w *ActiveWriter) checkOriginID(id string)error{
 if !w.cfg.ManagedReceipts{return nil}
 lock,err:=w.spool.lock(".release-lock",false);if err!=nil{return err};defer lock.Close()
 o,err:=w.spool.readOrigin();if err!=nil{return err}
 if err=o.verifyRoot(w.cfg.Root);err!=nil{return err}
 if id!=o.id()||o.Closed==o.Allocated{return ErrConflict}
 return nil
}
func(w *ActiveWriter) allocateOrigin() (string,error){
 s:=w.spool
 lock,err:=s.lock(".release-lock",false);if err!=nil{return "",err};defer lock.Close()
 o,err:=s.readOrigin();if err!=nil{return "",err}
 if err=o.verifyRoot(w.cfg.Root);err!=nil{return "",err}
 if o.Allocated!=o.Closed||o.Allocated==math.MaxUint64{return "",errors.New("sender: outstanding or exhausted origin sequence")}
 o.Allocated++
 if err=s.writeOrigin(o);err!=nil{return "",err}
 return o.id(),nil
}
// Called only after syncing the active namespace and proving the single
// active identity is absent. Empty allocation after restart is also safe.
func(w *ActiveWriter) closeOrigin(id string)error{
 if !w.cfg.ManagedReceipts{return nil}
 s:=w.spool
 lock,err:=s.lock(".release-lock",false);if err!=nil{return err};defer lock.Close()
 o,err:=s.readOrigin();if err!=nil{return err}
 if err=o.verifyRoot(w.cfg.Root);err!=nil{return err}
 if o.Allocated==o.Closed{return nil}
 if id!=""&&id!=o.id(){return ErrConflict}
 for _,ext:=range []string{".active",".sealed",".active2",".sealed2"}{
  if _,err=os.Lstat(filepath.Join(w.cfg.Root,o.id()+ext));!errors.Is(err,os.ErrNotExist){
   if err==nil{return errors.New("sender: origin still replayable")};return err
  }
 }
 if err=w.dirSync();err!=nil{return err}
 o.Closed=o.Allocated
 return s.writeOrigin(o)
}

// CompactReceipts removes at most max exact settled receipts for one
// managed lane. No age heuristic and no arbitrary-ID legacy compaction.
// The source release lock prevents concurrent publication; the durable
// closed sequence prevents active replay. A missing source directory,
// mismatched epoch, pending batch, or corrupt proof never authorizes removal.
func(p *Pool) CompactReceipts(s *ReleaseSpool,max int)(int,error){
 if p==nil||s==nil||max<1||overlaps(p.root,s.root){return 0,errors.New("sender: invalid receipt compaction")}
 lane,err:=s.lock(".handoff-lock",true);if err!=nil{return 0,err};defer lane.Close()
 lock,err:=s.lock(".release-lock",false);if err!=nil{return 0,err};defer lock.Close()
 o,err:=s.readOrigin();if errors.Is(err,os.ErrNotExist){return 0,nil};if err!=nil{return 0,err}
 if err=o.verifyRoot(o.ActiveRoot);err!=nil{return 0,err}
 // Confirm the two namespaces' prior publication/unlink operations before
 // relying on absence and the watermark.
 if err=(&Pool{root:s.root}).syncDir();err!=nil{return 0,err}
 p.mu.Lock();defer p.mu.Unlock()
 if p.lock==nil{return 0,errors.New("sender: closed pool")}
 entries,err:=os.ReadDir(p.root);if err!=nil{return 0,err}
 removed:=0
 if err=p.syncDir();err!=nil{return 0,err}
 for _,e:=range entries{
  if removed>=max{break}
  if !strings.HasSuffix(e.Name(),".ack"){continue}
  key:=strings.TrimSuffix(e.Name(),".ack")
  ack,err:=p.receipt(key);if err!=nil{return removed,err}
  d:=ack.Descriptor
  if d.SensorID!=o.Sensor||d.Stream!=o.Stream||d.SchemaVersion!=o.Version{continue}
  seq,ok:=o.sequence(d.BatchID);if !ok||seq>o.Closed{continue}
  if _,err=os.Lstat(s.path(key));err==nil{continue}else if !errors.Is(err,os.ErrNotExist){return removed,err}
  if _,err=os.Lstat(p.path(key,".batch"));err==nil{continue}else if !errors.Is(err,os.ErrNotExist){return removed,err}
  info,err:=e.Info();if err!=nil{return removed,err}
  if err=os.Remove(p.path(key,".ack"));err!=nil{p.accountingValid=false;return removed,errors.Join(err,p.syncDir())}
  p.account(-info.Size())
  removed++
 }
 err=p.syncDir();if err!=nil{p.accountingValid=false}
 return removed,err
}

// VerifyManagedOrigin confirms the producer's persistent replay fence before
// sender startup. It never allocates identities or opens the active writer.
func(s *ReleaseSpool) VerifyManagedOrigin(activeRoot string)error{
 lock,err:=s.lock(".release-lock",false);if err!=nil{return err};defer lock.Close()
 o,err:=s.readOrigin();if err!=nil{return err}
 return o.verifyRoot(activeRoot)
}
