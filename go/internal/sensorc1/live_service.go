package sensorc1

import (
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "os"
 "path/filepath"
 "strings"
 "sync"
 "sync/atomic"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/go/internal/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/go/internal/sensorsor"
 "github.com/jackc/pgx/v5"
)

// LiveOptions is one independently supervised service. A commits; B reads
// custody independently and verifies committed rows. StateDir is private,
// role-specific, provisioned for this isolated clone and never in READY.
// After a database reset the operator MUST provision fresh state for A/B.
type LiveOptions struct {
 Directory, StateDir, Socket, Role, Side, Authorization string
 Sensor LiveSensor
 Relational bool
 Workers int // legacy fixed worker count; mutually exclusive with adaptive bounds
 MinWorkers, MaxWorkers int
 PollInterval time.Duration
 Report func(LiveProgress)
}
type LiveProgress struct {
 Side string
 Completed, Records, Deferred int64
}
type liveWorker interface {
 process(context.Context,string,sensoringest.ReadyReceipt)(bool,error)
 close()
}
type liveA struct{w *LocalPGWriter;o LiveOptions}
func(a *liveA)close(){_ = a.w.Close(context.Background())}
func(a *liveA)process(ctx context.Context,key string,_ sensoringest.ReadyReceipt)(bool,error){
 p,err:=PrepareLiveReady(a.o.Directory,key,a.o.Sensor,false,a.o.Relational);if err!=nil{return false,err}
 _,err=a.w.commitBulk(ctx,[]sensorsor.BatchSQL{p})
 return err==nil,err
}
type liveB struct{v *LocalPGVerifier;o LiveOptions}
func(b *liveB)close(){_ = b.v.Close(context.Background())}
func(b *liveB)process(ctx context.Context,key string,r sensoringest.ReadyReceipt)(bool,error){
 id:=sensorsor.ID("receiver-live-batch-v1",b.o.Sensor.SensorUUID,string(r.Stream),r.BatchID)
 // No worker waits for A. Missing completion leaves the original eligible
 // on the next discovery pass; independent full proof follows visibility.
 var ready bool
 if err:=b.v.conn.QueryRow(ctx,"SELECT EXISTS(SELECT 1 FROM pathfinder.sensor_batch_index_completion WHERE batch_id=$1::text::uuid)",id).Scan(&ready);err!=nil{return false,err}
 if !ready{return false,nil}
 p,err:=PrepareLiveReady(b.o.Directory,key,b.o.Sensor,true,b.o.Relational);if err!=nil{return false,err}
 err=b.v.VerifyCommitted(ctx,p,time.Millisecond,30*time.Second)
 return err==nil,err
}

// Marker is a local scheduling checkpoint, not canonical acceptance.
// Bind the exact immutable receipt and registered UUID to the service side.
func liveMarker(o LiveOptions,r sensoringest.ReadyReceipt) ([]byte,error){
 data,err:=json.Marshal(struct{Side,UUID string;Receipt sensoringest.ReadyReceipt}{o.Side,o.Sensor.SensorUUID,r});if err!=nil{return nil,err}
 h:=sha256.Sum256(data);return []byte(hex.EncodeToString(h[:])+"\n"),nil
}
func liveDone(path string,want []byte)(bool,error){
 i,err:=os.Lstat(path)
 if errors.Is(err,os.ErrNotExist){return false,nil};if err!=nil{return false,err}
 if !i.Mode().IsRegular()||i.Mode().Perm()!=0600||i.Size()!=int64(len(want)){return false,errors.New("C1 live: unsafe checkpoint")}
 b,err:=os.ReadFile(path);if err!=nil{return false,err}
 if string(b)!=string(want){return false,errors.New("C1 live: checkpoint conflicts with custody")}
 return true,nil
}
func liveSyncDir(path string)error{f,err:=os.Open(path);if err!=nil{return err};defer f.Close();return f.Sync()}
func livePublish(path string,body []byte)error{
 root:=filepath.Dir(path)
 f,err:=os.CreateTemp(root,".pending-");if err!=nil{return err}
 defer os.Remove(f.Name())
 if _,err=f.Write(body);err!=nil{f.Close();return err}
 if err=f.Sync();err!=nil{f.Close();return err}
 if err=f.Close();err!=nil{return err}
 if err=os.Link(f.Name(),path);err!=nil{
  if !errors.Is(err,os.ErrExist){return err}
  if _,err=liveDone(path,body);err!=nil{return err}
 }
 if err=liveSyncDir(root);err!=nil{return err}
 if err=os.Remove(f.Name());err!=nil{return err}
 return liveSyncDir(root)
}
func liveDirectory(path string,mode os.FileMode)error{
 if !filepath.IsAbs(path)||filepath.Clean(path)!=path||path=="/"{return errors.New("C1 live: canonical absolute directory required")}
 resolved,err:=filepath.EvalSymlinks(path);if err!=nil||resolved!=path{return errors.New("C1 live: unsafe directory path")}
 info,err:=os.Lstat(path);if err!=nil{return err}
 if !info.IsDir()||info.Mode().Perm()!=mode{return errors.New("C1 live: unsafe directory mode")}
 return nil
}
func liveRegister(ctx context.Context,o LiveOptions,query func(context.Context,string,...any)pgx.Row)(string,error){
 var id,oid string
 err:=query(ctx,"SELECT sensor_id::text,(SELECT oid::text FROM pg_database WHERE datname=current_database()) FROM pathfinder.sensor WHERE sensor_key=$1",o.Sensor.SensorID).Scan(&id,&oid)
 if err!=nil{return "",err}
 if id!=o.Sensor.SensorUUID{return "",errors.New("C1 live: registered sensor UUID differs")}
 return oid,nil
}

// RunLive is restricted by the existing clone-only SQL constructors.
// No archive roster, unbounded in-memory seen set, or evidence deletion.
// Directory reconciliation is streaming and bounded; at most Workers
// originals plus a bounded queue are admitted. One scan drains before
// another starts, so a key cannot be scheduled twice within one process.
func RunLive(ctx context.Context,o LiveOptions)(err error){
 minWorkers,maxWorkers,valid:=liveWorkerBounds(o)
 if ctx==nil||!valid||o.PollInterval<time.Second||o.PollInterval>time.Minute||o.Authorization!=CloneWriteAuthorization||
 (o.Side!="a"&&o.Side!="b")||!safeID.MatchString(o.Sensor.SensorID)||!uuidPattern.MatchString(o.Sensor.SensorUUID){return errors.New("C1 live: invalid configuration")}
 if err=liveDirectory(o.Directory,0750);err!=nil{return err}
 if err=liveDirectory(o.StateDir,0700);err!=nil{return err}
 if o.Directory==o.StateDir||strings.HasPrefix(o.StateDir,o.Directory+"/")||strings.HasPrefix(o.Directory,o.StateDir+"/"){return errors.New("C1 live: state and custody must be separate")}
 unlock,err:=lockLiveState(o.StateDir);if err!=nil{return err};defer unlock()
 first,dbOID,err:=openLiveWorker(ctx,o)
 if err!=nil{return err}
 // Transfer ownership only after the state binding has been validated.
 defer func(){if first!=nil{first.close()}}()
 // Side, target DB and registered sensor must stay constant across restarts.
 binding,err:=json.Marshal([]string{"pathfinder-live-state-v1",o.Side,o.Directory,o.Socket,CloneDatabase,dbOID,o.Role,o.Sensor.SensorID,o.Sensor.SensorUUID});if err!=nil{return err}
 if o.Relational{
  binding,err=json.Marshal([]string{"pathfinder-live-relational-state-v1",o.Side,o.Directory,o.Socket,CloneDatabase,dbOID,o.Role,o.Sensor.SensorID,o.Sensor.SensorUUID});if err!=nil{return err}
 }
 path:=filepath.Join(o.StateDir,".binding")
 ok,err:=liveDone(path,binding);if err!=nil{return err}
 if !ok{if err=livePublish(path,binding);err!=nil{return err}}
 pool:=newLivePool(ctx,minWorkers,maxWorkers,first,func(c context.Context)(liveWorker,error){
  w,oid,e:=openLiveWorker(c,o)
  if e!=nil{return nil,e}
  if oid!=dbOID{w.close();return nil,errors.New("C1 live: database identity differs across workers")}
  return w,nil
 },o.Side)
 first=nil
 defer pool.close()
 discovery:=liveDiscovery{}
 for{
  if ctx.Err()!=nil{return nil}
  if pool.ctx.Err()!=nil{return context.Cause(pool.ctx)}
  keys,full:=discovery.next(o.Directory,time.Now())
  progress,err:=liveScanKeys(o,pool,keys,full)
  discovery.deferred=progress.Deferred>0
  if o.Report!=nil{o.Report(progress)}
  if err!=nil{if ctx.Err()!=nil{return nil};return err}
  timer:=time.NewTimer(o.PollInterval)
  select{case <-pool.ctx.Done():timer.Stop();if ctx.Err()!=nil{return nil};return context.Cause(pool.ctx);case <-timer.C:}
 }
}
func liveScanKeys(o LiveOptions,pool *livePool,keys []string,full bool)(LiveProgress,error){
 progress:=LiveProgress{Side:o.Side}
 if !full&&len(keys)==0{return progress,nil}
 ctx:=pool.ctx
 var mu sync.Mutex
 var outstanding atomic.Int64
 outstanding.Store(1) // submission sentinel; workers may finish while discovery runs
 drained:=make(chan struct{})
 finished:=func(){if outstanding.Add(-1)==0{close(drained)}}
 submit:=func(key string)error{
  outstanding.Add(1)
  job:=func(w liveWorker){
   defer finished()
   if ctx.Err()!=nil{return}
   r,e:=sensoringest.ReadReadyReceipt(o.Directory,key)
   if e!=nil{pool.cancel(e);return}
   if r.SensorID!=o.Sensor.SensorID{pool.cancel(errors.New("C1 live: unregistered READY sensor"));return}
   marker,e:=liveMarker(o,r);if e!=nil{pool.cancel(e);return}
   path:=filepath.Join(o.StateDir,key+".done")
   done,e:=liveDone(path,marker);if e!=nil{pool.cancel(e);return}
   if done{return}
   done,e=w.process(ctx,key,r);if e!=nil{pool.cancel(e);return}
   if done{if e=livePublish(path,marker);e!=nil{pool.cancel(e);return}}
   mu.Lock()
   if done{progress.Completed++;progress.Records+=int64(r.RecordCount);pool.records.Add(int64(r.RecordCount));pool.units.Add(1)}else{progress.Deferred++}
   mu.Unlock()
  }
  select{case <-ctx.Done():finished();return context.Cause(ctx);case pool.jobs<-job:return nil}
 }
 scan:=func()error{
  if !full{
   // A hint is advisory and may repeat or refer to an absent object.
   // Deduplicate only this bounded hint window; READY remains authority.
   seen:=make(map[string]bool,len(keys))
   for _,key:=range keys{
    if seen[key]{continue};seen[key]=true
    i,e:=os.Lstat(filepath.Join(o.Directory,key+".ready.json"))
    if errors.Is(e,os.ErrNotExist){continue};if e!=nil{return e}
    if !i.Mode().IsRegular(){return errors.New("C1 live: invalid hinted READY object")}
    if e:=submit(key);e!=nil{return e}
   }
   return nil
  }
  f,e:=os.Open(o.Directory);if e!=nil{return e};defer f.Close()
  for{
   entries,e:=f.ReadDir(128)
   for _,entry:=range entries{
    if !strings.HasSuffix(entry.Name(),".ready.json"){continue}
    key:=strings.TrimSuffix(entry.Name(),".ready.json")
    if !localDigest(key)||!entry.Type().IsRegular(){return errors.New("C1 live: invalid READY namespace")}
    if e:=submit(key);e!=nil{return e}
   }
   if e==io.EOF{return nil};if e!=nil{return e}
  }
 }
 if e:=scan();e!=nil{pool.cancel(e)}
 finished()
 // Cancellation can abandon queued work. There is no waiter goroutine or
 // success checkpoint for those jobs; restart reconciliation retries them.
 select{case <-drained:case <-ctx.Done():}
 mu.Lock();defer mu.Unlock()
 return progress,context.Cause(ctx)
}
