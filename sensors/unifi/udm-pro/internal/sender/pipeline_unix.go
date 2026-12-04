//go:build linux || freebsd || darwin

package sender

import(
 "bytes"
 "context"
 "sync"
 "errors"
 "fmt"
 "io"
 "os"
 "path/filepath"
 "syscall"
 "time"
)

var ErrPipelineCapacity=fmt.Errorf("%w: both producer source slots occupied",ErrSpoolCapacity)

// The queue has at most two sequence slots, including any outstanding
// allocation without a source file. A single publication owner works on
// the oldest immutable source outside the live writer mutex. Unlink and
// contiguous origin closure are serialized with the next allocation.
func(w *ActiveWriter) notifyPipeline(){
 select{case w.wake<-struct{}{}:default:}
}
func(w *ActiveWriter) detachLocked()error{
 if w.id==""{return nil}
 if len(w.pending)>=2{return ErrPipelineCapacity}
 if err:=w.sealLocked();err!=nil{return err}
 w.pending=append(w.pending,w.sourceArtifact())
 w.id="";w.path="";w.size=0;w.count=0;w.sealed=false;w.linkedFormat=false;w.activeDigest=nil
 w.notifyPipeline()
 return nil
}
func(w *ActiveWriter) writePipelineLocked(record []byte,now time.Time)(int,error){
 if w.id!=""&&(w.sealed||w.size+len(record)>w.cfg.MaxBytes||w.count>=w.cfg.MaxRecords||now.Sub(w.started)>=w.cfg.RolloverInterval){
  if err:=w.detachLocked();err!=nil{return 0,err}
 }
 if w.file==nil{
  if len(w.pending)>=2{return 0,ErrPipelineCapacity}
  // A recovered allocation with no source must close in sequence before
  // another allocation. It is not a batch and cannot be published.
  if len(w.pending)>0&&w.pending[len(w.pending)-1].path==""{return 0,ErrPipelineCapacity}
  if err:=w.createLocked(now);err!=nil{return 0,err}
 }
 n,err:=w.file.Write(record)
 if err!=nil||n!=len(record){w.poisoned=true;if err==nil{err=io.ErrShortWrite};return n,err}
 w.acceptRecord(record)
 // Keep active sync progress even while maintenance is publishing the
 // preceding artifact. An accepted record is not retroactively rejected.
 if now.Sub(w.lastSync)>=w.cfg.SyncInterval{_ = w.syncLocked(now)}
 if w.size>=w.cfg.MaxBytes||w.count>=w.cfg.MaxRecords{w.notifyPipeline()}
 return n,nil
}
func(w *ActiveWriter) maintainActivePipeline(now time.Time)error{
 w.mu.Lock()
 if w.lock==nil||w.poisoned{w.mu.Unlock();return errors.New("sender: active writer not available")}
 var err error
 if w.id!=""&&(w.sealed||w.size>=w.cfg.MaxBytes||w.count>=w.cfg.MaxRecords||now.Sub(w.started)>=w.cfg.RolloverInterval){
  err=w.detachLocked()
 }else if w.file!=nil&&now.Sub(w.lastSync)>=w.cfg.SyncInterval{err=w.syncLocked(now)}
 w.mu.Unlock()
 return err
}
func(w *ActiveWriter) maintainPipeline(now time.Time)error{
 if err:=w.maintainActivePipeline(now);err!=nil{return err}
 return w.publishNext(func(src sourceArtifact)error{
  return w.spool.publishSealedSource(src,true,&w.releaseAdmission)
 })
}
func(w *ActiveWriter) publishNext(publish func(sourceArtifact)error)error{
 w.mu.Lock()
 if w.lock==nil||w.poisoned{w.mu.Unlock();return errors.New("sender: active writer not available")}
 if w.publishing||len(w.pending)==0{w.mu.Unlock();return nil}
 src:=w.pending[0];w.publishing=true
 w.mu.Unlock()
 var err error
 if src.path!=""{err=publish(src)}
 w.mu.Lock();defer w.mu.Unlock()
 w.publishing=false
 if err!=nil{return err}
 if len(w.pending)==0||w.pending[0]!=src{return ErrConflict}
 if err=w.finishSourceLocked(src);err!=nil{return err}
 if len(w.pending)>0{w.notifyPipeline()}
 return nil
}
func(w *ActiveWriter) finishSourceLocked(src sourceArtifact)error{
 if src.path!=""{
  if err:=os.Remove(src.path);err!=nil{w.poisoned=true;return err}
 }
 if err:=w.dirSync();err!=nil{w.poisoned=true;return err}
 if err:=w.closeOrigin(src.id);err!=nil{w.poisoned=true;return err}
 w.released+=uint64(src.count)
 w.pending[0]=sourceArtifact{}
 w.pending=w.pending[1:]
 w.signalCapacityLocked()
 return nil
}
func(w *ActiveWriter) closePipelineLocked()error{
 if w.poisoned{return errors.New("sender: pipeline fault; preserve and recover source")}
 // No worker is admitted here; caller holds mu and has joined maintenance.
 if err:=w.detachLocked();err!=nil{return err}
 for len(w.pending)>0{
  src:=w.pending[0]
  if src.path!=""{
   if err:=w.spool.publishSealedSource(src,true,&w.releaseAdmission);err!=nil{return err}
  }
  if err:=w.finishSourceLocked(src);err!=nil{return err}
 }
 return nil
}

// Recovery never appends to an interrupted file. Validate the bounded
// namespace first, then seal recovered active2 and enqueue both identities
// in sequence. A missing identity represents an allocated-but-not-created
// or already-unlinked source and closes only in contiguous order.
func(w *ActiveWriter) recoverPipeline()error{
 binding:=[]byte(w.spool.sensor+"\n"+w.spool.stream+"\n"+w.spool.version+"\n")
 path:=filepath.Join(w.cfg.Root,".lane")
 prior,err:=readBounded(path,1024)
 if errors.Is(err,os.ErrNotExist){
  if err=(&Pool{root:w.cfg.Root}).publish(path,binding);err!=nil{return err}
 }else if err!=nil{return err}else if !bytes.Equal(prior,binding){return ErrConflict}
 // No other producer holds the exclusive writer lock.
 lock,err:=w.spool.lock(".release-lock",false);if err!=nil{return err}
 origin,err:=w.spool.readOrigin();lock.Close()
 if err!=nil{return err}
 if origin.Format!=originV2{return ErrConflict}
 if err=origin.verifyRoot(w.cfg.Root);err!=nil{return err}
 entries,err:=os.ReadDir(w.cfg.Root);if err!=nil{return err}
 found:=map[string]sourceArtifact{}
 var empty []string
 var temps []string
 for _,e:=range entries{
  name:=e.Name()
  if name==".lane"||name==".writer-lock"{continue}
  info,err:=e.Info();if err!=nil{return err}
  if !info.Mode().IsRegular(){return ErrConflict}
  path:=filepath.Join(w.cfg.Root,name)
  if len(name)>=9&&name[:9]==".pending-"{temps=append(temps,path);continue}
  ext:=filepath.Ext(name);id:=name[:len(name)-len(ext)]
  if (ext!=".active2"&&ext!=".sealed2")||!origin.outstanding(id){return fmt.Errorf("sender: unexpected pipeline source %q",name)}
  if _,ok:=found[id];ok{return ErrConflict}
  if ext==".active2"&&id!=origin.id(){return ErrConflict}
  src:=sourceArtifact{path:path,id:id,linked:true,sealed:ext==".sealed2"}
  if !src.sealed&&info.Size()==linkedPrefixBytes{empty=append(empty,path);found[id]=sourceArtifact{id:id};continue}
  facts,_,err:=w.spool.readSourceFacts(src);if err!=nil{return fmt.Errorf("sender: retained pipeline source %s: %w",id,err)}
  src.size=facts.PayloadBytes;src.count=facts.RecordCount;found[id]=src
 }
 for _,path:=range append(temps,empty...){if err=os.Remove(path);err!=nil{return err}}
 if err=w.dirSync();err!=nil{return err}
 for n:=origin.Closed;n<origin.Allocated;{
  n++
  id:=origin.idAt(n)
  src,ok:=found[id];if !ok{src=sourceArtifact{id:id}}
  if src.path==""&&len(w.pending)==0{
   if err=w.closeOrigin(id);err!=nil{return err}
   continue
  }
  if src.path!=""&&!src.sealed{
   w.id=src.id;w.path=src.path;w.size=src.size;w.count=src.count;w.linkedFormat=true
   w.file,err=os.OpenFile(w.path,os.O_WRONLY|syscall.O_NOFOLLOW,0);if err!=nil{return err}
   if err=w.detachLocked();err!=nil{return err}
  }else{w.pending=append(w.pending,src)}
 }
 if len(w.pending)>0{w.notifyPipeline()}
 return nil
}

// Separate active synchronization and publication loops. A slow publication
// cannot postpone the idle active timer; filesystem and short shared-lock
// stalls remain possible. Join both admitted loops before Close.
func(w *ActiveWriter) runPipelineMaintenance(parent context.Context,report func(error))error{
 ctx,cancel:=context.WithCancel(parent);defer cancel()
 done:=make(chan error,2)
 var reporting sync.Mutex
 run:=func(step func()error,wake <-chan struct{}){
  tick:=time.NewTicker(w.cfg.SyncInterval);defer tick.Stop()
  for{
   if ctx.Err()!=nil{done<-nil;return}
   if err:=step();err!=nil{
    if report!=nil{reporting.Lock();report(err);reporting.Unlock()}
    if !errors.Is(err,ErrSpoolCapacity)&&!errors.Is(err,ErrVolumeCapacity){done<-err;return}
   }
   select{case <-ctx.Done():done<-nil;return;case <-tick.C:case <-wake:}
  }
 }
 go run(func()error{return w.maintainActivePipeline(time.Now())},nil)
 go run(func()error{return w.publishNext(func(src sourceArtifact)error{
  return w.spool.publishSealedSource(src,true,&w.releaseAdmission)
 })},w.wake)
 first:=<-done;cancel()
 return errors.Join(first,<-done)
}

// Broadcast only after durable source closure. Separate from the
// publisher's work notification; a waiter cannot consume its wake.
// Lazy allocation avoids creating a channel on every successful batch.
func(w *ActiveWriter) signalCapacityLocked(){
 if w.capacityWake!=nil{close(w.capacityWake);w.capacityWake=nil}
}
