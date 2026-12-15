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
 "sort"
 "strings"
 "sync"
 "sync/atomic"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
 "github.com/jackc/pgx/v5"
 "github.com/jackc/pgx/v5/pgconn"
)

// LiveOptions is one independently supervised service. A commits; B reads
// custody independently and verifies committed rows. StateDir is private,
// role-specific, provisioned for this isolated clone and never in READY.
// After a database reset the operator MUST provision fresh state for A/B.
type LiveOptions struct {
 Directory, StateDir, Socket, Role, Side, Authorization string
 Sensor LiveSensor
 Sensors []LiveSensor // explicit multi-sensor roster, exclusive with legacy single identity
 Relational bool
 VerificationRoot string // B-only writable, receiver read-only
 ExpirationDisposition bool // explicit B-only expired-original disposition
 V7Admission bool // explicitly enabled only after schema and retention acceptance
 WirelessAdmission bool // explicit matched wireless runtime gate
 MixedAdmission bool // explicit A/B mixed-age admission support
 Workers int // legacy fixed worker count; mutually exclusive with adaptive bounds
 MinWorkers, MaxWorkers int
 PollInterval time.Duration
 Report func(LiveProgress)
}
type LiveProgress struct {
 Side string
 Completed, Records, Deferred int64
 ControlPending int64 // missing sparse protocol partitions requested by A
 RetentionBlocked int64 // retained READY originals blocked by the admission floor
 ExpiredBatches,ExpiredRecords int64
 MixedBatches,MixedRetainedRecords,MixedExpiredRecords int64
}
type liveWorker interface {
 process(context.Context,string,sensoringest.ReadyReceipt)(bool,error)
 close()
}
type liveA struct{w *LocalPGWriter;o LiveOptions}
func(a *liveA)close(){_ = a.w.Close(context.Background())}
func(a liveA)process(ctx context.Context,key string,r sensoringest.ReadyReceipt)(done bool,err error){
 if a.o.V7Admission&&r.Stream==sensoringest.Observations{
  release,e:=enterLiveObservationGate(ctx,a.w.conn);if e!=nil{return false,e}
  defer func(){if e:=release();e!=nil{done=false;err=errors.Join(err,e)}}()
 }
 sensor,ok:=a.o.sensorFor(r.SensorID);if !ok{return false,errors.New("C1 live: unregistered READY sensor")};a.o.Sensor=sensor
 if bulk.IsWirelessStream(string(r.Stream)){if !a.o.WirelessAdmission{return false,sensoringest.ErrUnsupported};done,e:=processWirelessA(ctx,a.w.conn,a.o.Directory,key,a.o.Sensor,r);if a.o.MixedAdmission&&(liveRetentionBlocked(e)||errors.Is(e,errLiveOriginalConflict)){n,ok,x:=processWirelessLateA(ctx,a.w.conn,a.o.Directory,key,a.o.Sensor,r);if x!=nil{return false,x};if ok{return false,&liveMixedOutcome{Retained:n}}};return done,e}
 if a.o.Relational{
  _,err:=a.w.commitLiveRelational(ctx,a.o.Directory,key,a.o.Sensor,liveProjectionRecords,liveProjectionSourceBytes)
  if a.o.MixedAdmission&&(liveRetentionBlocked(err)||errors.Is(err,errLiveOriginalConflict)){
   count,ok,e:=a.w.commitMixedOriginal(ctx,a.o.Directory,key,a.o.Sensor);if e!=nil{return false,e}
   if ok{return false,&liveMixedOutcome{Retained:count}}
  }
  return err==nil,err
 }
 p,err:=PrepareLiveReady(a.o.Directory,key,a.o.Sensor,false,a.o.Relational);if err!=nil{return false,err}
 _,err=a.w.commitBulk(ctx,[]sensorsor.BatchSQL{p})
 return err==nil,err
}
type liveB struct{v *LocalPGVerifier;o LiveOptions}
func(b *liveB)close(){_ = b.v.Close(context.Background())}
func(b liveB)process(ctx context.Context,key string,r sensoringest.ReadyReceipt)(done bool,err error){
 if b.o.V7Admission&&r.Stream==sensoringest.Observations{
  release,e:=enterLiveObservationGate(ctx,b.v.conn);if e!=nil{return false,e}
  defer func(){if e:=release();e!=nil{done=false;err=errors.Join(err,e)}}()
 }
 sensor,ok:=b.o.sensorFor(r.SensorID);if !ok{return false,errors.New("C1 live: unregistered READY sensor")};b.o.Sensor=sensor
 if bulk.IsWirelessStream(string(r.Stream)){if !b.o.WirelessAdmission{return false,sensoringest.ErrUnsupported};return processWirelessLateB(ctx,b.v.conn,b.o,key,r)}
 // Relational B checks completion inside its own read-only snapshot.
 // Avoid a second SQL request and a separate visibility decision.
 if b.o.Relational{
  if b.o.MixedAdmission{
   id:=sensorsor.ID("receiver-live-batch-v1",b.o.Sensor.SensorUUID,string(r.Stream),r.BatchID)
   pin,ok,e:=readMixedPin(ctx,b.v.conn,id);if e!=nil{return false,e}
   if ok{
    d,e:=sensoringest.NewMixedDisposition(r,pin.Floor,pin.Retained,pin.Original-pin.Retained,pin.Digest);if e!=nil{return false,e}
    already,e:=sensoringest.MixedProofPublished(b.o.VerificationRoot,key,r,d);if e!=nil{return false,e}
    if !already{
     if e=b.v.verifyLiveRelational(ctx,b.o.Directory,key,b.o.Sensor,liveProjectionRecords,liveProjectionSourceBytes,pin);e!=nil{return false,e}
     if e=sensoringest.PublishMixedProof(b.o.VerificationRoot,key,r,d);e!=nil{return false,e}
    }
    return false,&liveMixedOutcome{Retained:pin.Retained}
   }
  }
  var pins []mixedBatchPin
  if b.o.MixedAdmission{pins=append(pins,mixedBatchPin{})}
  err:=b.v.verifyLiveRelational(ctx,b.o.Directory,key,b.o.Sensor,liveProjectionRecords,liveProjectionSourceBytes,pins...)
  if errors.Is(err,errLiveMixedPending){return false,nil}
  if errors.Is(err,errLiveOriginalNotCommitted){
   if b.o.ExpirationDisposition{
    expired,e:=b.expireUnadmittedOriginal(ctx,key,r);if e!=nil{return false,e}
    if expired{return false,errLiveExpiredDisposition}
   }
   return false,nil
  }
  return err==nil,err
 }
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
 sensor,ok:=o.sensorFor(r.SensorID);if !ok{return nil,errors.New("C1 live: unregistered READY sensor")}
 data,err:=json.Marshal(struct{Side,UUID string;Receipt sensoringest.ReadyReceipt}{o.Side,sensor.SensorUUID,r});if err!=nil{return nil,err}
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
 // The file contents are already durable. Publish the final link and
 // remove the temporary name before one directory barrier. Neither
 // checkpoint success nor a B proof is issued before this barrier.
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
 var oid string
 for _,sensor:=range o.roster(){
  var id,actualOID string
  err:=query(ctx,"SELECT sensor_id::text,(SELECT oid::text FROM pg_database WHERE datname=current_database()) FROM pathfinder.sensor WHERE sensor_key=$1",sensor.SensorID).Scan(&id,&actualOID)
  if err!=nil{return "",err}
  if id!=sensor.SensorUUID||actualOID==""||(oid!=""&&oid!=actualOID){return "",errors.New("C1 live: registered sensor or database UUID differs")}
  oid=actualOID
 }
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
 (o.Side!="a"&&o.Side!="b")||!o.validRoster(){return errors.New("C1 live: invalid configuration")}
 if err=liveDirectory(o.Directory,0750);err!=nil{return err}
 if err=liveDirectory(o.StateDir,0700);err!=nil{return err}
 if o.V7Admission&&!o.Relational{return errors.New("C1 live: V7 requires relational mode")}
 if o.WirelessAdmission&&(!o.V7Admission||!o.Relational||o.Side=="b"&&o.VerificationRoot==""){return errors.New("C1 live: wireless requires V7 relational A and B proof root")}
 if o.MixedAdmission&&(!o.Relational||(o.Side=="b"&&(!o.ExpirationDisposition||o.VerificationRoot==""))){return errors.New("C1 live: mixed admission requires relational A and disposition-enabled independent B")}
 if o.ExpirationDisposition&&(!o.Relational||o.Side!="b"||o.VerificationRoot==""){return errors.New("C1 live: expired disposition requires independent relational B proof root")}
 if o.VerificationRoot!=""{
  if !o.Relational||o.Side!="b"||o.VerificationRoot==o.StateDir||strings.HasPrefix(o.VerificationRoot,o.StateDir+"/")||o.VerificationRoot==o.Directory||strings.HasPrefix(o.VerificationRoot,o.Directory+"/"){return errors.New("C1 live: separate relational B proof root required")}
  if err=sensoringest.CheckVerificationRoot(o.VerificationRoot);err!=nil{return err}
 }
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
 if len(o.Sensors)>0{
  roster:=append([]LiveSensor(nil),o.Sensors...);sort.Slice(roster,func(i,j int)bool{return roster[i].SensorID<roster[j].SensorID})
  parts:=[]string{"pathfinder-live-relational-roster-v1",o.Side,o.Directory,o.Socket,CloneDatabase,dbOID,o.Role}
  for _,s:=range roster{parts=append(parts,s.SensorID,s.SensorUUID)}
  binding,err=json.Marshal(parts);if err!=nil{return err}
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
 return runLiveDiscoveryLoop(ctx,o,pool)
}

// Shared bounded READY discovery loop. Candidate callers deliberately
// leave VerificationRoot empty: their proofs are published by the stage.
func runLiveDiscoveryLoop(ctx context.Context,o LiveOptions,pool *livePool,afterScan ...func()error)(err error){
 discovery:=liveDiscovery{}
 for{
  if ctx.Err()!=nil{return nil}
  if pool.ctx.Err()!=nil{return context.Cause(pool.ctx)}
  keys,full:=discovery.next(o.Directory,time.Now())
  if full&&o.Relational{if err=pruneRetiredCheckpoints(o);err!=nil{return err}}
  progress,err:=liveScanKeys(o,pool,keys,full)
  discovery.deferred=progress.Deferred>progress.RetentionBlocked
  if o.Report!=nil{o.Report(progress)}
  if err!=nil{if ctx.Err()!=nil{return nil};return err}
  for _,after:=range afterScan{if err=after();err!=nil{if ctx.Err()!=nil{return nil};return err}}
  timer:=time.NewTimer(o.PollInterval)
  select{case <-pool.ctx.Done():timer.Stop();if ctx.Err()!=nil{return nil};return context.Cause(pool.ctx);case <-timer.C:}
 }
}
func liveScanKeys(o LiveOptions,pool *livePool,keys []string,full bool)(LiveProgress,error){
 return liveScanKeysMode(o,pool,keys,full,nil)
}

// Retained runtime uses a persistent dispatch state; legacy callers retain
// the synchronous pass semantics for compatibility and existing tests.
func liveScanKeysMode(o LiveOptions,pool *livePool,keys []string,full bool,continuous *liveContinuousState)(LiveProgress,error){
 progress:=&LiveProgress{Side:o.Side}
 mu:=&sync.Mutex{}
 if continuous!=nil{progress=&continuous.progress;mu=&continuous.progressMu}
 if !full&&len(keys)==0{
  if continuous!=nil{return continuous.take(o.Side),context.Cause(pool.ctx)}
  return *progress,nil
 }
 ctx:=pool.ctx
 var outstanding atomic.Int64
 outstanding.Store(1) // submission sentinel; workers may finish while discovery runs
 drained:=make(chan struct{})
 finished:=func(){if outstanding.Add(-1)==0{close(drained)}}
 submit:=func(key string)error{
  if continuous!=nil&&!continuous.claim(key){return nil}
  outstanding.Add(1)
  finishKey:=func(){
   if continuous!=nil{continuous.release(key)}
   finished()
  }
  job:=func(w liveWorker){
   defer finishKey()
   if ctx.Err()!=nil{return}
   if o.Relational{
    if _,e:=sensoringest.ReadRetiredReceipt(o.Directory,key);e==nil{return}else if !errors.Is(e,os.ErrNotExist){pool.cancel(e);return}
   }
   r,e:=sensoringest.ReadReadyReceipt(o.Directory,key)
   if e!=nil{
    if o.Relational&&errors.Is(e,os.ErrNotExist){if _,retired:=sensoringest.ReadRetiredReceipt(o.Directory,key);retired==nil{return}}
    pool.cancel(e);return
   }
   if bulk.IsWirelessStream(string(r.Stream))&&!o.WirelessAdmission{pool.cancel(sensoringest.ErrUnsupported);return}
   if r.Stream==sensoringest.Observations&&r.SchemaVersion=="7"&&!o.V7Admission{pool.cancel(errors.New("C1 live: V7 admission not enabled"));return}
   if _,ok:=o.sensorFor(r.SensorID);!ok{pool.cancel(errors.New("C1 live: unregistered READY sensor"));return}
   marker,e:=liveMarker(o,r);if e!=nil{pool.cancel(e);return}
   path:=filepath.Join(o.StateDir,key+".done")
   done,e:=liveDone(path,marker);if e!=nil{pool.cancel(e);return}
   if done{
    if o.VerificationRoot!=""{
     if _,e=sensoringest.ReadRetiredReceipt(o.Directory,key);errors.Is(e,os.ErrNotExist){e=publishLiveProof(o,key,r)}
     if e!=nil{pool.cancel(e)}
    }
    return
   }
   holdPath:=filepath.Join(o.StateDir,key+".retention-blocked")
   if o.Relational&&o.Side=="a"{
    held,x:=liveDone(holdPath,marker);if x!=nil{pool.cancel(x);return}
    if held{mu.Lock();progress.Deferred++;progress.RetentionBlocked++;mu.Unlock();return}
   }
   done,e=w.process(ctx,key,r);if e!=nil{
    if o.V7Admission&&e==errLiveControlPending{mu.Lock();progress.Deferred++;progress.ControlPending++;mu.Unlock();return}
    var mixed *liveMixedOutcome
    if o.MixedAdmission&&errors.As(e,&mixed){
     if mixed.Retained<1||mixed.Retained>=r.RecordCount{pool.cancel(errors.New("C1 live: invalid mixed outcome"));return}
     if o.Side=="a"{if x:=livePublish(path,marker);x!=nil{pool.cancel(x);return}}
     mu.Lock();progress.Completed++;progress.Records+=int64(mixed.Retained);progress.MixedBatches++;progress.MixedRetainedRecords+=int64(mixed.Retained);progress.MixedExpiredRecords+=int64(r.RecordCount-mixed.Retained);pool.records.Add(int64(mixed.Retained));pool.units.Add(1);mu.Unlock();return
    }
    if o.Side=="b"&&o.ExpirationDisposition&&errors.Is(e,errLiveExpiredDisposition){
     mu.Lock();progress.ExpiredBatches++;progress.ExpiredRecords+=int64(r.RecordCount);mu.Unlock();return
    }
    // A known retention fence refusal is not a successful write or proof.
    // Preserve the original in READY, surface it, and continue other work.
    // All other database/constraint errors retain fail-closed behavior.
    if o.Relational&&o.Side=="a"&&liveRetentionBlocked(e){
     // The admission floor only advances. Pin the refused original in
     // private scheduling state rather than decoding it on every scan.
     // A hold is never a .done checkpoint or a B verification proof.
     if x:=livePublish(holdPath,marker);x!=nil{pool.cancel(x);return}
     mu.Lock();progress.Deferred++;progress.RetentionBlocked++;mu.Unlock();return
    }
    // A replay/checkpoint recovery may have raced a verified retirement.
    // Only missing source with an exact receiver tombstone is harmless.
    if o.Relational&&errors.Is(e,os.ErrNotExist){if retired,x:=sensoringest.ReadRetiredReceipt(o.Directory,key);x==nil&&retired==r{return}}
    pool.cancel(e);return
   }
   if done{
    if e=livePublish(path,marker);e!=nil{pool.cancel(e);return}
    if o.VerificationRoot!=""{if e=publishLiveProof(o,key,r);e!=nil{pool.cancel(e);return}}
   }
   mu.Lock()
   if done{progress.Completed++;progress.Records+=int64(r.RecordCount);pool.records.Add(int64(r.RecordCount));pool.units.Add(1)}else{progress.Deferred++}
   mu.Unlock()
  }
  select{case <-ctx.Done():finishKey();return context.Cause(ctx);case pool.jobs<-job:return nil}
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
 // Retained discovery must not wait for unrelated long-running originals.
 // In-flight ownership spans scans; only the worker may release a key.
 if continuous!=nil{return continuous.take(o.Side),context.Cause(ctx)}
 // Legacy synchronous callers still require a complete pass.
 select{case <-drained:case <-ctx.Done():}
 mu.Lock();defer mu.Unlock()
 return *progress,context.Cause(ctx)
}

// Remove only this service's obsolete scheduling markers after all
// receiver temporary names are absent. The durable retired receipt
// continues to protect against replays and stale discovery.
func pruneRetiredCheckpoints(o LiveOptions)error{
 prune:=func(root,suffix string)error{
  f,e:=os.Open(root);if e!=nil{return e};defer f.Close()
  changed:=false
  for{
   entries,err:=f.ReadDir(128)
   for _,entry:=range entries{
    if !strings.HasSuffix(entry.Name(),suffix){continue}
    key:=strings.TrimSuffix(entry.Name(),suffix)
    if !localDigest(key)||!entry.Type().IsRegular(){return errors.New("C1 live: invalid retirement checkpoint")}
    done,e:=sensoringest.RetiredComplete(o.Directory,key);if e!=nil{return e}
    if !done{continue}
    if e=os.Remove(filepath.Join(root,entry.Name()));e!=nil&&!errors.Is(e,os.ErrNotExist){return e}
    changed=true
   }
   if err!=nil{if err!=io.EOF{return err};break}
  }
  if changed{return liveSyncDir(root)}
  return nil
 }
 if e:=prune(o.StateDir,".done");e!=nil{return e}
 if o.Side=="a"{if e:=prune(o.StateDir,".retention-blocked");e!=nil{return e}}
 if o.VerificationRoot!=""{
  if e:=prune(o.VerificationRoot,sensoringest.VerifiedSuffix);e!=nil{return e}
  if o.ExpirationDisposition{if e:=prune(o.VerificationRoot,sensoringest.ExpiredSuffix);e!=nil{return e}}
  if o.MixedAdmission{return prune(o.VerificationRoot,sensoringest.MixedSuffix)}
 }
 return nil
}

// Match only the canonical admission-fence refusal. Never treat a generic
// check violation, timeout, or missing partition as a retention decision.
func liveRetentionBlocked(err error)bool{
 var pgErr *pgconn.PgError
 return errors.As(err,&pgErr)&&pgErr.Code=="23514"&&(pgErr.Message=="sensor batch outside admitted retention range"||pgErr.Message=="wireless original outside admitted retention range")
}

// A mixed outcome is successful for the retained subset only. B already
// published its distinct proof; the generic .verified path must not run.
type liveMixedOutcome struct{Retained int}
func(e *liveMixedOutcome)Error()string{return "C1 live: mixed original retained subset complete"}


func(o LiveOptions)roster()[]LiveSensor{
 if len(o.Sensors)>0{return o.Sensors}
 return []LiveSensor{o.Sensor}
}
func(o LiveOptions)sensorFor(id string)(LiveSensor,bool){
 for _,s:=range o.roster(){if s.SensorID==id{return s,true}}
 return LiveSensor{},false
}
func(o LiveOptions)validRoster()bool{
 if len(o.Sensors)>0&&(!o.Relational||o.Sensor!=(LiveSensor{})){return false}
 if len(o.Sensors)>256{return false}
 ids,uuids:=map[string]bool{},map[string]bool{}
 for _,s:=range o.roster(){
  u:=strings.ToLower(s.SensorUUID)
  if !safeID.MatchString(s.SensorID)||!uuidPattern.MatchString(s.SensorUUID)||ids[s.SensorID]||uuids[u]{return false}
  ids[s.SensorID]=true;uuids[u]=true
 }
 return true
}
