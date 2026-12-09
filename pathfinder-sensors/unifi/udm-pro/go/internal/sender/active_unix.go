//go:build linux || freebsd || darwin

package sender

import (
 "bytes"
 "context"
 "crypto/rand"
 "crypto/sha256"
 "hash"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "log"
 "os"
 "path/filepath"
 "strings"
 "sync"
 "syscall"
 "time"
)

// ActiveConfig bounds a single producer's open batch. ReleaseSpool has its
// own independent limit. No retention deletion is allowed in either area.
type ActiveConfig struct{
 Root string
 MaxBytes int // hard safety ceiling in record/time mode
 MaxRecords int
 RecordTimeOnly bool
 RolloverInterval time.Duration
 SyncInterval time.Duration
 Budget *VolumeBudget
 ManagedReceipts bool
 // LinkReleases uses a reserved header and same-filesystem publication.
 LinkReleases bool
 // Optional bounded two-artifact pipeline; requires linked managed mode.
 PipelineReleases bool
}
type ActiveStats struct{
 Bytes int
 Records int
 BatchID string
 Sealed bool
 Written uint64
 Released uint64
 Syncs uint64
 PayloadWrites uint64 // attempted serial payload writes, excluding headers
 PendingBytes,PendingRecords,PendingBatches int
}
// ActiveWriter is an io.Writer for exactly one newline-terminated JSON
// object per Write. Successful writes are OS-accepted, not fsync receipts;
// periodic Sync and every seal establish the durable boundary. An incomplete
// crash tail is retained and reported, never silently truncated.
type ActiveWriter struct{
 mu sync.Mutex
 cfg ActiveConfig
 spool *ReleaseSpool
 lock,file *os.File
 id,path string
 started,lastSync time.Time
 size,count int
 sealed,poisoned,running,linkedFormat bool
 written,released,syncs,payloadWrites uint64
 reservation *VolumeReservation
 activeDigest hash.Hash
 // Process-local seal identity; recovery never trusts this shortcut.
 liveSeal Release
 liveSealInfo os.FileInfo
 releaseAdmission releaseAdmission
 pending []sourceArtifact
 publishing bool
 wake chan struct{}
 capacityWake chan struct{}
 periodicSync *activePeriodicSync
}

func validActiveLimits(c ActiveConfig)bool{
 if c.MaxBytes<1||c.MaxRecords<1{return false}
 if c.RecordTimeOnly{return c.ManagedReceipts&&c.LinkReleases&&!c.PipelineReleases&&c.MaxBytes<=MaxManagedBatchBytes&&c.MaxRecords<=MaxManagedBatchRecords}
 return c.MaxBytes<=MaxBatchBytes&&c.MaxRecords<=MaxBatchRecords
}
func OpenActiveWriter(c ActiveConfig,s *ReleaseSpool)(*ActiveWriter,error){
 if s==nil||!filepath.IsAbs(c.Root)||filepath.Clean(c.Root)!=c.Root||
 !validActiveLimits(c)||
 c.RolloverInterval<=0||c.SyncInterval<=0||c.SyncInterval>c.RolloverInterval||
 overlaps(c.Root,s.root)||c.PipelineReleases&&!c.LinkReleases||c.LinkReleases&&!c.ManagedReceipts{return nil,errors.New("sender: invalid active writer configuration")}
 if err:=os.MkdirAll(c.Root,0700);err!=nil{return nil,err}
 real,err:=filepath.EvalSymlinks(c.Root);if err!=nil||real!=c.Root{return nil,errors.New("sender: unsafe active root")}
 real,err=filepath.EvalSymlinks(s.root);if err!=nil||real!=s.root{return nil,errors.New("sender: unsafe release root")}
 info,err:=os.Lstat(c.Root);if err!=nil{return nil,err}
 if !info.IsDir()||info.Mode().Perm()&0077!=0{return nil,errors.New("sender: active root must be private real directory")}
 if err:=c.Budget.checkRoot(c.Root);err!=nil{return nil,err}
 if c.LinkReleases{if err:=checkLinkVolume(c.Root,s.root);err!=nil{return nil,err}}
 if !sameBudget(c.Budget,s.budget){return nil,errors.New("sender: active and release budget mismatch")}
 f,err:=os.OpenFile(filepath.Join(c.Root,".writer-lock"),os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW,0600)
 if err!=nil{return nil,err}
 info,err=f.Stat();if err!=nil||!info.Mode().IsRegular(){f.Close();return nil,errors.New("sender: invalid writer lock")}
 if err=syscall.Flock(int(f.Fd()),syscall.LOCK_EX|syscall.LOCK_NB);err!=nil{f.Close();return nil,err}
 w:=&ActiveWriter{cfg:c,spool:s,lock:f,wake:make(chan struct{},1)}
 if err=w.initOrigin();err!=nil{f.Close();return nil,err}
 if c.PipelineReleases{err=w.recoverPipeline()}else{err=w.recover()}
 if err!=nil{if w.file!=nil{w.file.Close()};f.Close();return nil,err}
 return w,nil
}
func(w *ActiveWriter) dirSync()error{return (&Pool{root:w.cfg.Root}).syncDir()}
func(w *ActiveWriter) recover()error{
 binding:=[]byte(w.spool.sensor+"\n"+w.spool.stream+"\n"+w.spool.version+"\n")
 path:=filepath.Join(w.cfg.Root,".lane")
 prior,err:=readBounded(path,1024)
 if errors.Is(err,os.ErrNotExist){
  if err=(&Pool{root:w.cfg.Root}).publish(path,binding);err!=nil{return err}
 }else if err!=nil{return err}else if !bytes.Equal(prior,binding){return ErrConflict}
 entries,err:=os.ReadDir(w.cfg.Root);if err!=nil{return err}
 for _,e:=range entries{
  name:=e.Name()
  if name==".lane"||name==".writer-lock"{continue}
  info,err:=e.Info();if err!=nil{return err}
  if !info.Mode().IsRegular(){return errors.New("sender: unsafe active entry")}
  if strings.HasPrefix(name,".pending-"){if err=os.Remove(filepath.Join(w.cfg.Root,name));err!=nil{return err};continue}
  ext:=filepath.Ext(name);id:=strings.TrimSuffix(name,ext)
  if (ext!=".active"&&ext!=".sealed"&&ext!=".active2"&&ext!=".sealed2")||len(id)!=32||!isHexID(id)||w.id!=""{
   return fmt.Errorf("sender: unexpected active artifact %q",name)
  }
  if err=w.checkOriginID(id);err!=nil{return err}
  w.id=id;w.path=filepath.Join(w.cfg.Root,name);w.sealed=ext==".sealed"||ext==".sealed2";w.linkedFormat=ext==".active2"||ext==".sealed2"
  if w.linkedFormat{if !w.cfg.ManagedReceipts{return ErrConflict};if err=checkLinkVolume(w.cfg.Root,w.spool.root);err!=nil{return err}}
  emptySize:=int64(0);if w.linkedFormat{emptySize=linkedPrefixBytes}
  if info.Size()==emptySize&&!w.sealed{
   if err=os.Remove(w.path);err!=nil{return err}
   w.id="";w.path="";w.linkedFormat=false;continue
  }
  facts,_,err:=w.readActiveFacts()
  if err!=nil{return fmt.Errorf("sender: retained incomplete or corrupt active batch %s: %w",id,err)}
  w.size=facts.PayloadBytes;w.count=facts.RecordCount
  // Never append to a recovered artifact: the prior process might have
  // attempted release. Seal and reuse the exact original identity.
  if !w.sealed{
   w.file,err=os.OpenFile(w.path,os.O_WRONLY|syscall.O_NOFOLLOW,0);if err!=nil{return err}
   if err=w.sealLocked();err!=nil{return err}
  }
 }
 // Recovering a sealed release does not require available release capacity
 // at startup. First maintenance/write retries the exact publication.
 if err=w.dirSync();err!=nil{return err}
 if w.id==""{return w.closeOrigin("")}
 return nil
}
func isHexID(s string)bool{
 _,err:=hex.DecodeString(s);return err==nil&&s==strings.ToLower(s)
}
func(w *ActiveWriter) createLocked(now time.Time)error{
 bytesNeeded:=uint64(w.cfg.MaxBytes);if w.cfg.LinkReleases{bytesNeeded+=linkedPrefixBytes}
 reservation,err:=w.cfg.Budget.reserve(w.cfg.Root,bytesNeeded,false);if err!=nil{return err}
 var key string
 if w.cfg.ManagedReceipts{
  key,err=w.allocateOrigin()
  if err!=nil{w.poisoned=true;return errors.Join(err,reservation.Release())}
 }else{
  var id [16]byte
  if _,err=rand.Read(id[:]);err!=nil{return errors.Join(err,reservation.Release())}
  key=hex.EncodeToString(id[:])
 }
 ext:=".active";if w.cfg.LinkReleases{ext=".active2"}
 path:=filepath.Join(w.cfg.Root,key+ext)
 f,err:=os.OpenFile(path,os.O_CREATE|os.O_EXCL|os.O_WRONLY|syscall.O_NOFOLLOW,0600);if err!=nil{if w.cfg.ManagedReceipts{w.poisoned=true};return errors.Join(err,reservation.Release())}
 w.reservation=reservation
 w.file=f;w.id=key;w.path=path;w.started=now;w.lastSync=now;w.linkedFormat=w.cfg.LinkReleases
 w.activeDigest=nil
 w.liveSeal=Release{};w.liveSealInfo=nil
 if w.linkedFormat{
  w.activeDigest=sha256.New()
  prefix:=make([]byte,linkedPrefixBytes)
  n,e:=f.Write(prefix);if e!=nil||n!=len(prefix){w.poisoned=true;if e==nil{e=io.ErrShortWrite};return e}
 }
 if err=w.dirSync();err!=nil{w.poisoned=true;return err}
 return nil
}
// A single in-flight periodic synchronization pins the current file.
// Its result is published before reacquiring mu, so a sealing writer can
// join it while holding mu without deadlocking. Only the completion owner
// updates the durable progress or poisons the writer.
type activePeriodicSync struct{
 file *os.File
 started time.Time
 size int
 done chan struct{}
 err error
 elapsed time.Duration
}
func(w *ActiveWriter) finishPeriodicLocked(p *activePeriodicSync)error{
 <-p.done
 if w.periodicSync!=p{return p.err}
 w.periodicSync=nil
 if p.err!=nil{w.poisoned=true;return p.err}
 if w.file!=p.file{w.poisoned=true;return ErrConflict}
 // Use the start boundary, never the completion time: concurrent appends
 // are not necessarily included in this sync's durable coverage.
 w.lastSync=p.started;w.syncs++
 if w.cfg.RecordTimeOnly&&w.spool.stream=="observations"&&p.elapsed>=100*time.Millisecond{
  log.Printf("PATHFINDER_CAPTURE_SYNC duration_us=%d bytes=%d mode=periodic_unlocked",p.elapsed.Microseconds(),p.size)
 }
 return nil
}
func(w *ActiveWriter) joinPeriodicLocked()error{
 if p:=w.periodicSync;p!=nil{return w.finishPeriodicLocked(p)}
 return nil
}
// Called with mu held; always returns with mu held. Only the maintenance
// caller performs I/O, with no additional goroutine or queue per record.
// The file remains open until sealing/Close joins this exact operation.
func(w *ActiveWriter) periodicSyncLocked(now time.Time,syncFile func(*os.File)error)error{
 if w.file==nil||w.periodicSync!=nil{return nil}
 p:=&activePeriodicSync{file:w.file,started:now,size:w.size,done:make(chan struct{})}
 w.periodicSync=p
 w.mu.Unlock()
 started:=time.Now()
 p.err=syncFile(p.file)
 p.elapsed=time.Since(started)
 close(p.done)
 w.mu.Lock()
 return w.finishPeriodicLocked(p)
}
func(w *ActiveWriter) syncLocked(now time.Time)error{
 if err:=w.joinPeriodicLocked();err!=nil{return err}
 if w.file==nil{return nil}
 started:=time.Now()
 if err:=w.file.Sync();err!=nil{w.poisoned=true;return err}
 if elapsed:=time.Since(started);w.cfg.RecordTimeOnly&&w.spool.stream=="observations"&&elapsed>=100*time.Millisecond{log.Printf("PATHFINDER_CAPTURE_SYNC duration_us=%d bytes=%d mode=final_locked",elapsed.Microseconds(),w.size)}
 w.lastSync=now;w.syncs++
 return nil
}
func(w *ActiveWriter) sealLocked()error{
 if w.sealed||w.id==""{return nil}
 if w.poisoned||w.file==nil||w.count==0{return errors.New("sender: unsafe active seal")}
 // Join before touching the header, final fsync, rename or close.
 if err:=w.joinPeriodicLocked();err!=nil{return err}
 var liveFacts Release
 if w.linkedFormat{
  facts,err:=w.sealFacts();if err!=nil{w.poisoned=true;return err}
  if w.cfg.RecordTimeOnly&&w.activeDigest!=nil{liveFacts=facts}
  prefix,err:=linkedHeader(facts);if err!=nil{w.poisoned=true;return err}
  n,err:=w.file.WriteAt(prefix,0);if err!=nil||n!=len(prefix){w.poisoned=true;if err==nil{err=io.ErrShortWrite};return err}
 }
 if err:=w.syncLocked(time.Now());err!=nil{return err}
 if liveFacts.BatchID!=""{
  info,err:=w.file.Stat();if err!=nil{w.poisoned=true;return err}
  if !info.Mode().IsRegular()||info.Size()!=int64(linkedPrefixBytes+liveFacts.PayloadBytes){w.poisoned=true;return ErrConflict}
  w.liveSeal=liveFacts;w.liveSealInfo=info
 }
 if err:=w.file.Close();err!=nil{w.file=nil;w.poisoned=true;return err}
 w.file=nil
 ext:=".sealed";if w.linkedFormat{ext=".sealed2"}
 destination:=filepath.Join(w.cfg.Root,w.id+ext)
 // Only the exclusive writer owns this namespace. Reject a conflicting
 // destination instead of replacing a prior identity.
 if _,err:=os.Lstat(destination);!errors.Is(err,os.ErrNotExist){w.poisoned=true;return errors.New("sender: sealed destination exists or cannot be inspected")}
 if err:=os.Rename(w.path,destination);err!=nil{w.poisoned=true;return err}
 w.path=destination;w.sealed=true
 if err:=w.dirSync();err!=nil{w.poisoned=true;return err}
 err:=w.reservation.Release();w.reservation=nil
 if err!=nil{w.poisoned=true;return err}
 return nil
}
func(w *ActiveWriter) flushLocked()error{
 if w.poisoned{return errors.New("sender: active writer fault; preserve and recover source")}
 if w.id==""{return nil}
 started:=time.Now()
 records,size:=w.count,w.size
 fast:=false
 defer func(){if w.cfg.RecordTimeOnly&&w.spool.stream=="observations"{log.Printf("PATHFINDER_CAPTURE_ROLLOVER records=%d bytes=%d duration_us=%d live_seal=%t",records,size,time.Since(started).Microseconds(),fast)}}()
 if err:=w.sealLocked();err!=nil{return err}
 // Re-sync namespace before publication on every retry.
 if err:=w.dirSync();err!=nil{return err}
 if w.liveSealInfo!=nil{
  fast=true
  if err:=w.spool.publishLiveSeal(w.sourceArtifact(),w.liveSeal,w.liveSealInfo,&w.releaseAdmission);err!=nil{return err}
 }else if err:=w.spool.publishSealedSource(w.sourceArtifact(),w.cfg.ManagedReceipts,&w.releaseAdmission);err!=nil{return err}
 if err:=os.Remove(w.path);err!=nil{return err}
 // Clear only after unlink; failure to sync is terminal so an uncertain
 // directory transaction cannot permit a new active batch.
 if err:=w.dirSync();err!=nil{w.poisoned=true;return err}
 if err:=w.closeOrigin(w.id);err!=nil{w.poisoned=true;return err}
 w.released+=uint64(w.count)
 w.id="";w.path="";w.size=0;w.count=0;w.sealed=false;w.linkedFormat=false;w.activeDigest=nil
 w.liveSeal=Release{};w.liveSealInfo=nil
 return nil
}
func(w *ActiveWriter) Write(record []byte)(int,error){return w.writeRecord(record,nil)}
// Register a capacity waiter under the same lock as the rejection, so
// a publisher cannot release a slot between rejection and subscription.
func(w *ActiveWriter) validateRecord(record []byte)error{
 if len(record)<2||len(record)>w.cfg.MaxBytes||len(record)>MaxManagedRecordBytes+1||record[len(record)-1]!='\n'||
 bytes.Count(record,[]byte{'\n'})!=1{return errors.New("sender: invalid record boundary")}
 line:=bytes.TrimSpace(record)
 if len(line)==0||line[0]!='{'||!json.Valid(line){return errors.New("sender: invalid record JSON")}
 // V7 candidate custody only accepts its typed native write boundary.
 // Arbitrary JSON must not be mislabeled as the new wire version.
 if w.spool.stream=="observations"&&w.spool.version==CandidateObservationVersion{return errors.New("sender: V7 candidate requires native observation writer")}
 if wirelessLocal(w.spool.stream,w.spool.version){return errors.New("sender: wireless candidate requires typed producer writer")}
 return nil
}
func(w *ActiveWriter) writeRecord(record []byte,wait *<-chan struct{})(n int,err error){
 if err=w.validateRecord(record);err!=nil{return 0,err}
 return w.writePreparedRecord(record,wait)
}
func(w *ActiveWriter) writePreparedRecord(record []byte,wait *<-chan struct{})(n int,err error){
 w.mu.Lock();defer w.mu.Unlock()
 if wait!=nil{
  *wait=nil
  defer func(){
   if n==0&&errors.Is(err,ErrPipelineCapacity)&&!w.poisoned&&w.lock!=nil{
    if w.capacityWake==nil{w.capacityWake=make(chan struct{})}
    *wait=w.capacityWake
   }
  }()
 }
 if w.lock==nil||w.poisoned{return 0,errors.New("sender: active writer not available")}
 // This private path accepts bytes validated by the raw entry point or
 // constructed by the native V6 encoder. Bound every write independently.
 if len(record)<2||len(record)>w.cfg.MaxBytes||len(record)>MaxManagedRecordBytes+1||record[len(record)-1]!='\n'{return 0,errors.New("sender: invalid prepared record boundary")}
 now:=time.Now()
 if w.cfg.PipelineReleases{return w.writePipelineLocked(record,now)}
 if err:=w.prepareSerialLocked(len(record),now);err!=nil{return 0,err}
 w.payloadWrites++
 n,err=w.file.Write(record)
 if err!=nil||n!=len(record){w.poisoned=true;if err==nil{err=io.ErrShortWrite};return n,err}
 w.acceptRecord(record)
 // Do not return an error for a subsequent release failure after accepting
 // this record. The next maintenance or admission observes the failure.
 return n,nil
}
// prepareSerialLocked applies identical admission and rollover boundaries.
func(w *ActiveWriter) prepareSerialLocked(firstBytes int,now time.Time)error{
 if w.sealed||(w.count>0&&(w.size+firstBytes>w.cfg.MaxBytes||w.count>=w.cfg.MaxRecords||now.Sub(w.started)>=w.cfg.RolloverInterval)){
  if w.cfg.RecordTimeOnly&&!w.sealed&&w.size+firstBytes>w.cfg.MaxBytes&&w.count<w.cfg.MaxRecords&&now.Sub(w.started)<w.cfg.RolloverInterval{log.Printf("PATHFINDER_BATCH_SAFETY_ROLLOVER stream=%s bytes=%d records=%d limit=%d",w.spool.stream,w.size,w.count,w.cfg.MaxBytes)}
  if err:=w.flushLocked();err!=nil{return err}
 }
 if w.file==nil{if err:=w.createLocked(now);err!=nil{return err}}
 return nil
}
// Maintain is independently callable and never touches another producer.
func(w *ActiveWriter) Maintain(now time.Time)error{
 if w.cfg.PipelineReleases{return w.maintainPipeline(now)}
 w.mu.Lock();defer w.mu.Unlock()
 if w.lock==nil||w.poisoned{return errors.New("sender: active writer not available")}
 if w.sealed||(w.count>0&&((!w.cfg.RecordTimeOnly&&w.size>=w.cfg.MaxBytes)||w.count>=w.cfg.MaxRecords||now.Sub(w.started)>=w.cfg.RolloverInterval)){return w.flushLocked()}
 if w.file!=nil&&now.Sub(w.lastSync)>=w.cfg.SyncInterval{return w.periodicSyncLocked(now,(*os.File).Sync)}
 return nil
}
// RunMaintenance handles idle time rollover and periodic fsync. Capacity
// failure is reported and retried; a single lane does not block peers.
func(w *ActiveWriter) RunMaintenance(ctx context.Context,report func(error))error{
 if ctx==nil{return errors.New("sender: missing maintenance context")}
 w.mu.Lock()
 if w.lock==nil||w.running{w.mu.Unlock();return errors.New("sender: maintenance not available")}
 w.running=true;w.mu.Unlock()
 defer func(){w.mu.Lock();w.running=false;w.mu.Unlock()}()
 if w.cfg.PipelineReleases{return w.runPipelineMaintenance(ctx,report)}
 tick:=time.NewTicker(w.cfg.SyncInterval);defer tick.Stop()
 for{
  if ctx.Err()!=nil{return nil}
  if err:=w.Maintain(time.Now());err!=nil{
   if report!=nil{report(err)}
   if !errors.Is(err,ErrSpoolCapacity)&&!errors.Is(err,ErrVolumeCapacity){return err}
  }
  select{case <-ctx.Done():return nil;case <-tick.C:case <-w.wake:}
 }
}
func(w *ActiveWriter) Stats()ActiveStats{
 w.mu.Lock();defer w.mu.Unlock()
 st:=ActiveStats{Bytes:w.size,Records:w.count,BatchID:w.id,Sealed:w.sealed,Written:w.written,Released:w.released,Syncs:w.syncs,PayloadWrites:w.payloadWrites}
 for _,src:=range w.pending{st.PendingBytes+=src.size;st.PendingRecords+=src.count;st.PendingBatches++}
 return st
}
// Close flushes the exact current batch if possible. On capacity failure
// the sealed source remains for recovery. Stop maintenance first.
func(w *ActiveWriter) Close()error{
 w.mu.Lock();defer w.mu.Unlock()
 if w.lock==nil{return nil}
 if w.running||w.publishing{return errors.New("sender: stop maintenance and publication before close")}
 err:=w.joinPeriodicLocked()
 if err==nil{
  if w.cfg.PipelineReleases{err=w.closePipelineLocked()}else{err=w.flushLocked()}
 }
 if w.file!=nil{err=errors.Join(err,w.file.Sync(),w.file.Close());w.file=nil}
 err=errors.Join(err,w.reservation.Release());w.reservation=nil
 err=errors.Join(err,w.lock.Close());w.lock=nil
 w.signalCapacityLocked()
 return err
}
