package sensorc1

import(
 "context"
 "encoding/json"
 "errors"
 "os"
 "path/filepath"
 "sort"
 "strings"
 "sync/atomic"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "github.com/jackc/pgx/v5"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/retention"
)

// Adapter for the existing adaptive pool and READY scanner. Each worker
// has one prepared stage connection; never calls the legacy proof writer.
type relationalLiveWorker struct{
 dispatch *relationalDispatch
 options LiveOptions
 conn *pgx.Conn
}
func(w *relationalLiveWorker)close(){_ = w.conn.Close(context.Background())}
func(w *relationalLiveWorker)process(ctx context.Context,key string,r sensoringest.ReadyReceipt)(bool,error){
 sensor,ok:=w.options.sensorFor(r.SensorID);if !ok{return false,errors.New("unregistered retained stage sensor")}
 // B must not wait for A inside a worker. Wireless verification needs
 // an explicit missing-A gate, wired verification already has one.
 if w.dispatch.role==relationalRoleB&&(string(r.Stream)=="wifi"||string(r.Stream)=="bluetooth_classic"||string(r.Stream)=="bluetooth_le"){
  batch:=sensorsor.ID("receiver-live-batch-v1",sensor.SensorUUID,string(r.Stream),r.BatchID)
  var exists bool
  if e:=w.conn.QueryRow(ctx,"SELECT EXISTS(SELECT 1 FROM pathfinder_a_stage.batch_completion WHERE batch_id=$1::uuid)",batch).Scan(&exists);e!=nil{return false,e}
  if !exists{return false,nil}
 }
 if w.dispatch.role==relationalRoleC{
  // Only absence of the actual B handoff is a scheduling deferral.
  // Conflicting/corrupt proof and SQL errors remain fail-closed.
  if _,e:=sensoringest.ReadCorrelationVerificationProof(w.dispatch.opts.BRoot,key,r);e!=nil{
   if errors.Is(e,os.ErrNotExist){return false,nil}
   return false,e
  }
 }
 _,e:=w.dispatch.process(ctx,key,sensor)
 if w.dispatch.role==relationalRoleA&&errors.Is(e,errSlotLabCapacity){
  // COPY transaction has already rolled back. Keep original in READY
  // custody and ask the bounded manager for capacity, then defer.
  if e=manageNativeSlots(ctx,w.conn,int64(r.RecordCount),int64(r.PayloadBytes));e!=nil{return false,e}
  return false,nil
 }
 if w.dispatch.role==relationalRoleB&&errors.Is(e,errLiveOriginalNotCommitted){return false,nil}
 if w.dispatch.role==relationalRoleC&&retention.IsRetainedPartitionMissing(e){return false,nil}
 return e==nil,e
}
func(d *relationalDispatch)connection()*pgx.Conn{
 if d==nil{return nil}
 switch d.role{
 case relationalRoleA:if d.a!=nil{return d.a.conn}
 case relationalRoleB:if d.b!=nil{return d.b.conn}
 case relationalRoleC:if d.c!=nil{return d.c.conn}
 case relationalRoleReclaim:if d.reclaim!=nil{return d.reclaim.conn}
 }
 return nil
}

// Internal candidate runner; the factory must open a fresh, separately
// provisioned role connection for each worker. No new CLI or production
// role grants here. Reclamation uses a different discovery source and is
// not allowed in this READY-only loop.
func runRelationalLive(ctx context.Context,o LiveOptions,opts relationalDispatchOptions,open func(context.Context)(*relationalDispatch,error))(err error){
 minWorkers,maxWorkers,valid:=liveWorkerBounds(o)
 if ctx==nil||open==nil||!valid||o.PollInterval<time.Second||o.PollInterval>time.Minute||
 o.Authorization!=CloneWriteAuthorization||!o.Relational||!o.V7Admission||!o.WirelessAdmission||
 o.VerificationRoot!=""||o.MixedAdmission||o.ExpirationDisposition||!o.validRoster()||
 (o.Side!="a"&&o.Side!="b"&&o.Side!="c")||o.Directory!=opts.ReadyRoot{
  return errors.New("invalid retained live candidate configuration")
 }
 if err=liveDirectory(o.StateDir,0700);err!=nil{return err}
 if err=sensoringest.CheckCorrelationPublicationRoots(opts.ReadyRoot,opts.BRoot,opts.CRoot,opts.Contract);err!=nil{return err}
 for _,root:=range []string{opts.ReadyRoot,opts.BRoot,opts.CRoot}{
  if root==o.StateDir||strings.HasPrefix(root,o.StateDir+"/")||strings.HasPrefix(o.StateDir,root+"/"){return errors.New("retained live state aliases evidence root")}
 }
 unlock,err:=lockLiveState(o.StateDir);if err!=nil{return err};defer unlock()
 prepare:=func(c context.Context)(liveWorker,string,error){
  d,e:=open(c);if e!=nil{return nil,"",e}
  conn:=d.connection();if conn==nil{return nil,"",errors.New("missing retained stage connection")}
  fail:=func(e error)(liveWorker,string,error){_ = conn.Close(context.Background());return nil,"",e}
  if e=d.validate();e!=nil{return fail(e)}
  if string(d.role)!=o.Side||d.opts!=opts{return fail(errors.New("retained live worker binding mismatch"))}
  var user,contract string
  if e=conn.QueryRow(c,"SELECT current_user").Scan(&user);e!=nil{return fail(e)}
  if d.role==relationalRoleC{
   if e=conn.QueryRow(c,"SELECT pathfinder_c_retained.retained_contract()").Scan(&contract);e!=nil{return fail(e)}
   if contract!=opts.Contract{return fail(errors.New("retained live contract mismatch"))}
  }
  if user!=o.Role{return fail(errors.New("retained live SQL identity mismatch"))}
  oid,e:=liveRegister(c,o,conn.QueryRow);if e!=nil{return fail(e)}
  return &relationalLiveWorker{dispatch:d,options:o,conn:conn},oid,nil
 }
 first,oid,err:=prepare(ctx);if err!=nil{return err}
 defer func(){if first!=nil{first.close()}}()
 roster:=append([]LiveSensor(nil),o.roster()...);sort.Slice(roster,func(i,j int)bool{return roster[i].SensorID<roster[j].SensorID})
 binding,err:=json.Marshal(struct{Epoch,Side,DB,OID,Role,Socket string;Options relationalDispatchOptions;Roster []LiveSensor}{
 "pathfinder-retained-live-v1",o.Side,CloneDatabase,oid,o.Role,o.Socket,opts,roster})
 if err!=nil{return err}
 path:=filepath.Join(o.StateDir,".binding")
 exists,err:=liveDone(path,binding);if err!=nil{return err}
 if !exists{if err=livePublish(path,binding);err!=nil{return err}}
 // Native B/C discovery reads only committed slot members. A retains its
 // receiver-owned READY discovery. The discovery connection is read-only
 // in its use, independently validated, and never executes stage work.
 var discovery *relationalLiveWorker
 if o.Side!="a"&&first.(*relationalLiveWorker).dispatch.slotRouting{
  w,actual,e:=prepare(ctx);if e!=nil{return e}
  if actual!=oid{w.close();return errors.New("native discovery database identity changed")}
  discovery=w.(*relationalLiveWorker)
  defer discovery.close()
 }
 pool:=newRetainedLivePool(ctx,minWorkers,maxWorkers,first,func(c context.Context)(liveWorker,error){
  w,actual,e:=prepare(c);if e!=nil{return nil,e}
  if actual!=oid{w.close();return nil,errors.New("retained worker database identity changed")}
  return w,nil
 },o.Side)
 first=nil
 gc:=relationalProofGC{};defer func(){pool.close();gc.close()}()
 if o.Side=="a"{return runRetainedContinuousLoop(ctx,o,pool)}
 runLoop:=func(after func()error)error{
  if discovery!=nil{return runNativeEligibleLoop(ctx,o,opts,pool,discovery.conn,after)}
  return runRetainedContinuousLoop(ctx,o,pool,after)
 }
 // At most one proof cleanup job is queued or active. It owns the GC
 // cursor exclusively; discovery never waits for the cleanup to finish.
 var gcPending atomic.Bool
 var lastGC time.Time
 return runLoop(func()error{
  if time.Since(lastGC)<o.PollInterval||!gcPending.CompareAndSwap(false,true){return nil}
  select{
  case pool.jobs<-func(worker liveWorker){
   defer gcPending.Store(false)
   w,ok:=worker.(*relationalLiveWorker);if !ok{pool.cancel(errors.New("invalid proof cleanup worker"));return}
   pass,cancel:=context.WithTimeout(pool.ctx,o.PollInterval);defer cancel()
   _,e:=gc.pass(pass,w.conn,o,opts,128)
   if e!=nil&&!errors.Is(e,context.DeadlineExceeded){pool.cancel(e)}
  }:
   lastGC=time.Now()
   return nil
  case <-pool.ctx.Done():gcPending.Store(false);return context.Cause(pool.ctx)
  }
 })
}
