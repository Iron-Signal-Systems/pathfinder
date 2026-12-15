package sensorc1

import (
 "context"
 "encoding/json"
 "errors"
 "path/filepath"
 "sort"
 "strings"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
 "github.com/jackc/pgx/v5"
)

// Predecessor live A/B runtime exists only for isolated regression coverage.
// Retained service executables use RunRetainedStage and runRelationalLive.
// Keep the shared pool and discovery primitives in normal source.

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

func openLiveWorker(ctx context.Context,o LiveOptions)(liveWorker,string,error){
 var w liveWorker
 var query func(context.Context,string,...any)pgx.Row
 var conn *pgx.Conn
 if o.Side=="a"{
  a,e:=OpenLocalPGWriter(ctx,o.Socket,o.Role,o.Authorization,o.Relational);if e!=nil{return nil,"",e}
  w=&liveA{a,o};query=a.conn.QueryRow;conn=a.conn
 }else{
  b,e:=OpenLocalPGVerifier(ctx,o.Socket,o.Role,o.Relational);if e!=nil{return nil,"",e}
  w=&liveB{b,o};query=b.conn.QueryRow;conn=b.conn
 }
 if o.WirelessAdmission{
  tables:=[]string{"sensor_wifi_fact","sensor_wifi_suite","sensor_wifi_ie","sensor_wifi_observation","sensor_bt_classic_fact","sensor_bt_classic_service","sensor_bt_classic_eir","sensor_bt_classic_observation","sensor_ble_fact","sensor_ble_service","sensor_ble_ad","sensor_ble_manufacturer","sensor_ble_observation"}
  if e:=localCatalogPrivileges(ctx,conn,tables,o.Side=="a");e!=nil{w.close();return nil,"",e}
  var enabled bool
  if e:=query(ctx,"SELECT EXISTS(SELECT 1 FROM pg_constraint WHERE conrelid='pathfinder.sensor_batch'::regclass AND conname='sensor_batch_wire_schema_wireless_check' AND convalidated)").Scan(&enabled);e!=nil||!enabled{w.close();return nil,"",sensoringest.ErrUnsupported}
 }
 oid,e:=liveRegister(ctx,o,query)
 if e!=nil{w.close();return nil,"",e}
 return w,oid,nil
}
// Expiry is never inferred from an A error or from receiver timestamps
// alone. B independently reads the committed admission floor and proves
// the full original, including the exact observed range. An existing
// canonical batch must always follow normal relational verification.
func(b *liveB)expireUnadmittedOriginal(ctx context.Context,key string,r sensoringest.ReadyReceipt)(bool,error){
 if !b.o.ExpirationDisposition||b.o.VerificationRoot==""||!r.HasObservedRange(){return false,nil}
 id:=sensorsor.ID("receiver-live-batch-v1",b.o.Sensor.SensorUUID,string(r.Stream),r.BatchID)
 var absent,below bool
 e:=b.v.conn.QueryRow(ctx,`SELECT NOT EXISTS(SELECT 1 FROM pathfinder.sensor_batch WHERE batch_id=$1::text::uuid),
 (SELECT admitted_from>$3::timestamptz FROM pathfinder.sensor_retention_floor WHERE stream=$2)`,id,string(r.Stream),r.LastObservedAt).Scan(&absent,&below)
 if e!=nil||!absent||!below{return false,e}
 already,e:=sensoringest.ExpirationProofPublished(b.o.VerificationRoot,key,r)
 if e!=nil||already{return already,e}
 // A no-op emitter keeps the independent source proof bounded. The
 // underlying visitor verifies full payload digest, count and range.
 plan,e:=prepareLiveRelational(ctx,b.o.Directory,key,b.o.Sensor,true,liveProjectionRecords,liveProjectionSourceBytes,func(liveProjectionChunk)error{return nil})
 if e!=nil{return false,e}
 if plan.BatchUUID!=id||!plan.Evidence.First.Equal(r.FirstObservedAt)||!plan.Evidence.Last.Equal(r.LastObservedAt)||plan.Evidence.Count!=r.RecordCount{return false,errors.New("C1 live: expired original metadata differs")}
 if !fullyExpiredAt(r.LastObservedAt,plan.Evidence.Last){return false,errors.New("C1 live: inconsistent expiration range")}
 // Recheck absence and the floor after source verification. The floor
 // only advances and its insert trigger prevents a new older batch.
 e=b.v.conn.QueryRow(ctx,`SELECT NOT EXISTS(SELECT 1 FROM pathfinder.sensor_batch WHERE batch_id=$1::text::uuid),
 (SELECT admitted_from>$3::timestamptz FROM pathfinder.sensor_retention_floor WHERE stream=$2)`,id,string(r.Stream),plan.Evidence.Last).Scan(&absent,&below)
 if e!=nil||!absent||!below{return false,e}
 if e=sensoringest.PublishExpirationProof(b.o.VerificationRoot,key,r);e!=nil{return false,e}
 return true,nil
}

// Exact original end must agree with independently computed end.
func fullyExpiredAt(receiptEnd,sourceEnd time.Time)bool{
 return !receiptEnd.IsZero()&&receiptEnd.Equal(sourceEnd)
}
