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
const originV1="pathfinder-producer-origin/1"
const originV2="pathfinder-producer-origin/2"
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
 if (o.Format!=originV1&&o.Format!=originV2)||o.Sensor!=s.sensor||o.Stream!=s.stream||o.Version!=s.version||
 len(o.Epoch)!=16||!isHexID(o.Epoch)||o.Closed>o.Allocated||o.Allocated-o.Closed>o.window()||!filepath.IsAbs(o.ActiveRoot)||overlaps(o.ActiveRoot,s.root){
  return o,ErrConflict
 }
 return o,nil
}
func(o originState) idAt(seq uint64)string{return fmt.Sprintf("%s%016x",o.Epoch,seq)}
func(o originState) id()string{return o.idAt(o.Allocated)}
func(o originState) window()uint64{if o.Format==originV2{return 2};return 1}
func(o originState) outstanding(id string)bool{
 n,ok:=o.sequence(id);return ok&&n>o.Closed&&n<=o.Allocated
}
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
 if err==nil{
  if err=o.verifyRoot(w.cfg.Root);err!=nil{return err}
  if o.Format==originV2&&!w.cfg.PipelineReleases{return errors.New("sender: pipelined origin requires pipelined writer")}
  // An existing origin may advance formats only when no active IDs are
  // outstanding; retain its epoch and exact high-water marks.
  if w.cfg.PipelineReleases&&o.Format==originV1{
   if o.Allocated!=o.Closed{return errors.New("sender: drain legacy active source before pipeline upgrade")}
   o.Format=originV2;return s.writeOrigin(o)
  }
  return nil
 }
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
 format:=originV1;if w.cfg.PipelineReleases{format=originV2}
 o=originState{Format:format,Sensor:s.sensor,Stream:s.stream,Version:s.version,
 ActiveRoot:w.cfg.Root,Device:dev,Inode:ino,Epoch:hex.EncodeToString(epoch[:])}
 return s.writeOrigin(o)
}
func(w *ActiveWriter) checkOriginID(id string)error{
 if !w.cfg.ManagedReceipts{return nil}
 lock,err:=w.spool.lock(".release-lock",false);if err!=nil{return err};defer lock.Close()
 o,err:=w.spool.readOrigin();if err!=nil{return err}
 if err=o.verifyRoot(w.cfg.Root);err!=nil{return err}
 if !o.outstanding(id){return ErrConflict}
 return nil
}
func(w *ActiveWriter) allocateOrigin() (string,error){
 s:=w.spool
 lock,err:=s.lock(".release-lock",false);if err!=nil{return "",err};defer lock.Close()
 o,err:=s.readOrigin();if err!=nil{return "",err}
 if err=o.verifyRoot(w.cfg.Root);err!=nil{return "",err}
 if o.Allocated-o.Closed>=o.window()||o.Allocated==math.MaxUint64{return "",errors.New("sender: outstanding or exhausted origin sequence")}
 if o.Allocated>o.Closed{
  // The older identity must already be sealed, never concurrently open.
  path:=filepath.Join(w.cfg.Root,o.id()+".sealed2")
  info,e:=os.Lstat(path);if e!=nil{return "",e}
  if !info.Mode().IsRegular(){return "",ErrConflict}
  if err=w.dirSync();err!=nil{return "",err}
 }
 o.Allocated++
 if err=s.writeOrigin(o);err!=nil{return "",err}
 return o.id(),nil
}
// Advance only the oldest outstanding sequence after proving its source
// absent. Never close a newer sequence over an older replayable artifact.
func(w *ActiveWriter) closeOrigin(id string)error{
 if !w.cfg.ManagedReceipts{return nil}
 s:=w.spool
 lock,err:=s.lock(".release-lock",false);if err!=nil{return err};defer lock.Close()
 o,err:=s.readOrigin();if err!=nil{return err}
 if err=o.verifyRoot(w.cfg.Root);err!=nil{return err}
 if o.Allocated==o.Closed{return nil}
 if id==""{
  // Legacy recovery convenience only. Pipeline recovery explicitly
  // closes each proven-absent sequence in order.
  if o.Allocated-o.Closed!=1{return ErrConflict}
  id=o.id()
 }
 if id!=o.idAt(o.Closed+1){return ErrConflict}
 for _,ext:=range []string{".active",".sealed",".active2",".sealed2"}{
  if _,err=os.Lstat(filepath.Join(w.cfg.Root,id+ext));!errors.Is(err,os.ErrNotExist){
   if err==nil{return errors.New("sender: origin still replayable")};return err
  }
 }
 if err=w.dirSync();err!=nil{return err}
 o.Closed++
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
 if !p.receiptsValid{if err=p.rebuildReceipts();err!=nil{return 0,err}}
 bucket:=p.receipts[receiptLane(o.Sensor,o.Stream,o.Version)]
 removed:=0
 if len(bucket)==0{return 0,nil}
 if err=p.syncDir();err!=nil{return 0,err}
 // The index selects candidates only. Read and validate the exact receipt
 // again before deletion, and preserve the source/pool absence gates.
 for key,d:=range bucket{
  if removed>=max{break}
  seq,ok:=o.sequence(d.BatchID);if !ok||seq>o.Closed{continue}
  if _,err=os.Lstat(s.path(key));err==nil{continue}else if !errors.Is(err,os.ErrNotExist){return removed,errors.Join(err,p.syncDir())}
  if _,err=os.Lstat(p.path(key,".batch"));err==nil{continue}else if !errors.Is(err,os.ErrNotExist){return removed,errors.Join(err,p.syncDir())}
  ack,e:=p.receipt(key)
  if e!=nil||ack.Descriptor!=d{p.receiptsValid=false;return removed,errors.Join(e,ErrReceipt,p.syncDir())}
  info,e:=os.Lstat(p.path(key,".ack"));if e!=nil{p.receiptsValid=false;return removed,errors.Join(e,p.syncDir())}
  if err=os.Remove(p.path(key,".ack"));err!=nil{p.accountingValid=false;p.receiptsValid=false;return removed,errors.Join(err,p.syncDir())}
  p.account(-info.Size());delete(bucket,key);removed++
 }
 err=p.syncDir();if err!=nil{p.accountingValid=false;p.receiptsValid=false}
 return removed,err
}

// VerifyManagedOrigin confirms the producer's persistent replay fence before
// sender startup. It never allocates identities or opens the active writer.
func(s *ReleaseSpool) VerifyManagedOrigin(activeRoot string)error{
 lock,err:=s.lock(".release-lock",false);if err!=nil{return err};defer lock.Close()
 o,err:=s.readOrigin();if err!=nil{return err}
 return o.verifyRoot(activeRoot)
}
