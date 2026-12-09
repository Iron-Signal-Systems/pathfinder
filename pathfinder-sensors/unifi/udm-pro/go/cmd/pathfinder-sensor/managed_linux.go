//go:build linux

package main

import(
 "context"
 "encoding/json"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/interfaces"
 "errors"
 "flag"
 "fmt"
 "io"
 "os"
 "os/signal"
 "path/filepath"
 "sync"
 "syscall"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/capture"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/conntrackhistory"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/healthhistory"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/identityhistory"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/sender"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/storage"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/managedprofile"
)

type managedLane struct{
 writer *sender.ActiveWriter
 store *sender.ProducerStore
}
func openManagedLanes(c managedConfig)(map[string]managedLane,error){
 // Never reuse the legacy rolling output directory. The dedicated root
 // must be private, and all custody subdirectories are fixed by contract.
 if err:=os.MkdirAll(c.Root,0700);err!=nil{return nil,err}
 info,err:=os.Lstat(c.Root);if err!=nil{return nil,err}
 real,err:=filepath.EvalSymlinks(c.Root);if err!=nil||real!=c.Root||!info.IsDir()||info.Mode().Perm()&0077!=0{return nil,errors.New("managed root must be a private real directory")}
 entries,err:=os.ReadDir(c.Root);if err!=nil{return nil,err}
 for _,e:=range entries{
  switch e.Name(){case "volume","active","release","pool":if !e.IsDir(){return nil,errors.New("unsafe managed root entry")}
  default:return nil,fmt.Errorf("unexpected managed root entry %q; use a dedicated root",e.Name())}
 }
 if err:=managedprofile.CheckCandidateCustody(c.Root,c.Lanes);err!=nil{return nil,err}
 budget,err:=sender.OpenVolumeBudget(filepath.Join(c.Root,"volume"),c.MinFreeBytes,c.SettlementReserveBytes);if err!=nil{return nil,err}
 lanes:=map[string]managedLane{}
 fail:=func(err error)(map[string]managedLane,error){
  for _,l:=range lanes{err=errors.Join(err,l.writer.Close())};return nil,err
 }
 for _,stream:=range c.enabledStreams(){
  version:="1";if stream=="observations"{version=c.observationVersion()}else if stream=="health"{version="2"}
  l:=c.Lanes[stream]
  spool,err:=sender.OpenReleaseSpoolWithBudget(filepath.Join(c.Root,"release",stream),c.SensorID,stream,version,l.ReleaseBytes,budget)
  if err!=nil{return fail(err)}
  w,err:=sender.OpenActiveWriter(sender.ActiveConfig{Root:filepath.Join(c.Root,"active",stream),MaxBytes:l.byteCeiling(),MaxRecords:l.BatchRecords,RecordTimeOnly:l.BatchSafetyBytes!=0,RolloverInterval:seconds(l.RolloverSeconds),SyncInterval:seconds(l.SyncSeconds),Budget:budget,ManagedReceipts:true,LinkReleases:l.linkedPublication(),PipelineReleases:l.PipelineReleases},spool)
  if err!=nil{return fail(err)}
  store,err:=sender.NewProducerStore(w);if err!=nil{w.Close();return fail(err)}
  lanes[stream]=managedLane{w,store}
 }
 return lanes,nil
}
func managedObserve(args []string)error{
 flags:=flag.NewFlagSet("observe-managed",flag.ContinueOnError)
 path:=flags.String("config","","managed producer JSON configuration")
 expectedRoot:=flags.String("expected-root","","require exact managed custody root")
 candidateOnly:=flags.Bool("candidate-local-only",false,"explicit isolated V7 local custody; no network sender")
 wirelessOnly:=flags.Bool("wireless-local-only",false,"explicit isolated wireless candidate custody; no sender admission")
 wirelessBulk:=flags.Bool("enable-wireless-bulk",false,"explicit isolated candidate wireless custody with matching sender")
 check:=flags.Bool("check-config",false,"validate configuration and hostname without opening custody or capture sockets")
 if err:=flags.Parse(args);err!=nil{return err}
 if *path==""||flags.NArg()!=0{return errors.New("observe-managed requires --config")}
 c,err:=loadManagedConfig(*path);if err!=nil{return err}
 if (c.observationVersion()=="7")!=*candidateOnly{return errors.New("V7 requires explicit --candidate-local-only; V6 must not use it")}
 if *wirelessOnly&&*wirelessBulk||(c.WiFi!=nil||c.Bluetooth!=nil)!=(*wirelessOnly||*wirelessBulk){return errors.New("wireless lanes require one explicit wireless gate")}
 if *wirelessBulk&&c.UploadRegistrationSocket==""{return errors.New("wireless bulk requires registered upload socket")}
 if (*wirelessOnly||*wirelessBulk)&&*expectedRoot==""{return errors.New("wireless candidate requires explicit isolated --expected-root")}
 if *expectedRoot!=""&&c.Root!=*expectedRoot{return errors.New("managed custody root differs from installation policy")}
 host,err:=os.Hostname();if err!=nil||host!=c.SensorID{return errors.New("configured sensor ID must match current hostname")}
 if *check{fmt.Fprintln(os.Stderr,"PATHFINDER_PRODUCER_CONFIG_PASS capture=false custody=false");return nil}
 lanes,err:=openManagedLanes(c);if err!=nil{return err}
 diagnostics:=&lockedWriter{writer:os.Stderr}
 ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop()
 return runManagedCollection(ctx,c,lanes,diagnostics)
}

// A startup validation failure stops the attempt. Once running, one
// producer's failure stops only that producer; peers and health remain
// active until operator shutdown. No sender or network delivery here.
func runManagedCollection(ctx context.Context,c managedConfig,lanes map[string]managedLane,diagnostics io.Writer)error{
 lifecycle:=newManagedLifecycle(time.Now().UTC(),c.enabledStreams()...)
 var allErr error
 var errMu sync.Mutex
 report:=func(stream string,err error){
  if err==nil{return}
  errMu.Lock();allErr=errors.Join(allErr,fmt.Errorf("%s: %w",stream,err));errMu.Unlock()
  fmt.Fprintf(diagnostics,"managed producer %s: %v\n",stream,err)
 }
 // Periodic identity/health errors are reported by their native counters
 // and diagnostics; do not grow an in-memory error chain each interval.
 warning:=func(stream string,err error){fmt.Fprintf(diagnostics,"managed producer %s warning: %v\n",stream,err)}
 cleanup:=func()error{
  var e error;for _,l:=range lanes{e=errors.Join(e,l.writer.Close())};return e
 }
 contexts:=map[string]context.Context{}
 stops:=map[string]context.CancelFunc{}
 defer func(){for _,cancel:=range stops{cancel()}}()
 for _,name:=range c.enabledStreams(){
  laneCtx,cancel:=context.WithCancel(ctx)
  contexts[name]=laneCtx;stops[name]=cancel
  l:=c.Lanes[name]
  if l.AdmissionWaitMS>0{
   lane:=lanes[name]
   store,err:=sender.NewRetryingProducerStore(lane.writer,laneCtx,time.Duration(l.AdmissionWaitMS)*time.Millisecond,time.Duration(l.AdmissionRetryMS)*time.Millisecond)
   if err!=nil{return errors.Join(err,cleanup())}
   lane.store=store;lanes[name]=lane
  }
 }
 var conn *conntrackhistory.Recorder
 var ident *identityhistory.Recorder
 var err error
 if lane,ok:=lanes["conntrack"];ok{
  conn,err=conntrackhistory.NewRecorder(conntrackhistory.RecorderOptions{Store:lane.store,SocketBufferBytes:c.ConntrackSocketBytes})
  if err!=nil{return errors.Join(err,cleanup())}
 }
 if lane,ok:=lanes["identity"];ok{
  ident,err=identityhistory.NewRecorder(identityhistory.RecorderOptions{Store:lane.store,LeasePath:c.LeasePath,HostsPath:c.HostsPath,Interval:seconds(c.IdentityIntervalSeconds),OnError:func(err error){warning("identity",err)}})
  if err!=nil{return errors.Join(err,conn.Close(),cleanup())}
 }
 health,err:=healthhistory.NewRecorder(healthhistory.RecorderOptions{Store:lanes["health"].store,Interval:seconds(c.HealthIntervalSeconds)})
 if err!=nil{return errors.Join(err,conn.Close(),ident.Close(),cleanup())}
 metrics:=capture.NewMetrics(c.Interfaces)
 var maintenance sync.WaitGroup
 for _,stream:=range c.enabledStreams(){
  name:=stream
  laneCtx,cancel:=contexts[name],stops[name]
  maintenance.Add(1)
  go func(){
   defer maintenance.Done()
   err:=lanes[name].writer.RunMaintenance(laneCtx,func(err error){warning(name,err)})
   if err!=nil{lifecycle.set(name,healthhistory.ProducerFailed);report(name,err);cancel()}
  }()
 }
 var producers sync.WaitGroup
 launch:=func(name string,fn func(context.Context)error){
  producers.Add(1)
  go func(){
   defer producers.Done()
   lifecycle.set(name,healthhistory.ProducerRunning)
   err:=fn(contexts[name])
   if err!=nil||contexts[name].Err()==nil{
    if err==nil{err=errors.New("producer exited unexpectedly")}
    lifecycle.set(name,healthhistory.ProducerFailed);report(name,err)
   }else{lifecycle.set(name,healthhistory.ProducerStopped)}
   stops[name]()
  }()
 }
 launch("observations",func(cctx context.Context)error{
  opts:=capture.Options{ObservationSchema:c.observationVersion(),Promiscuous:c.Promiscuous,Interfaces:c.Interfaces,SelfExclusions:c.SelfExclusions,Metrics:metrics,ObservationQueue:c.ObservationQueue,ObservationWriteBytes:c.ObservationWriteBytes,Output:lanes["observations"].store,SocketBufferBytes:c.PacketSocketBytes}
  if c.DynamicCapture!=nil{
   d:=c.DynamicCapture
   opts.Dynamic=&interfaces.SupervisorConfig{PollInterval:seconds(d.PollSeconds),StopTimeout:seconds(d.StopSeconds),MaxWorkers:d.MaxWorkers}
   opts.WorkerEvent=func(e interfaces.WorkerEvent){raw,_:=json.Marshal(e);fmt.Fprintf(diagnostics,"PATHFINDER_CAPTURE_WORKER %s\n",raw)}
  }
  if c.UploadRegistrationSocket!=""{
   return runRegisteredCapture(cctx,c.UploadRegistrationSocket,opts,diagnostics)
  }
  return capture.Observe(cctx,opts)
 })
 launchRadioProducers(c,lanes,diagnostics,func(names []string,fn func(context.Context)error){
  producers.Add(1)
  go func(){
   defer producers.Done()
   child,cancel:=context.WithCancel(ctx);defer cancel()
   for _,name:=range names{lifecycle.set(name,healthhistory.ProducerRunning);stop:=context.AfterFunc(contexts[name],cancel);defer stop()}
   e:=fn(child)
   for _,name:=range names{
    if e!=nil||child.Err()==nil{if e==nil{e=errors.New("radio producer exited unexpectedly")};lifecycle.set(name,healthhistory.ProducerFailed);report(name,e)}else{lifecycle.set(name,healthhistory.ProducerStopped)}
    stops[name]()
   }
  }()
 })
 if conn!=nil{launch("conntrack",conn.Run)}
 if ident!=nil{launch("identity",func(cctx context.Context)error{ident.Run(cctx.Done());return nil})}
 // Health owns its own writer. It never substitutes rolling-store
 // statistics for the sender pool, and it records the final snapshot
 // after the other producers have stopped.
 writeHealth:=func(final bool)error{
  captureStats:=metrics.Snapshot()
  connStats,identityStats:=conntrackhistory.DisabledStats(),identityhistory.DisabledStats()
  if conn!=nil{connStats=conn.Stats()}
  if ident!=nil{identityStats=ident.Stats()}
  q:=metrics.QueueDiagnostics()
  fmt.Fprintf(diagnostics,"PATHFINDER_CAPTURE_QUEUE depth=%d capacity=%d high_water=%d blocked_sends=%d blocked_total_us=%d blocked_max_us=%d writer_max_us=%d\n",q.Depth,q.Capacity,q.HighWater,q.Blocked,q.BlockedTime.Microseconds(),q.BlockedMax.Microseconds(),q.WriterMax.Microseconds())
  fmt.Fprintf(diagnostics,"PATHFINDER_CAPTURE_SELF_EXCLUSION frames=%d rules=%d\n",metrics.SelfExcluded(),len(c.SelfExclusions))
  active:=lanes["observations"].writer.Stats()
  fmt.Fprintf(diagnostics,"PATHFINDER_CAPTURE_WRITES records=%d payload_write_calls=%d coalesce_bytes=%d\n",active.Written,active.PayloadWrites,c.ObservationWriteBytes)
  reportRadioHealth(c,lanes,diagnostics)
  states:=lifecycle.snapshot(func(name string)sender.PressureStats{return lanes[name].store.PressureStats()})
  // Preserve the admitted health/2 roster; radio diagnostics are separate.
  admitted:=states[:0];for _,state:=range states{switch state.Stream{case "observations","health","identity","conntrack":admitted=append(admitted,state)}};states=admitted
  // Older readers ignore lifecycle metadata. Conservatively withhold
  // capture coverage and conntrack enabled status after a lane stops.
  for _,state:=range states{
   if state.State==healthhistory.ProducerRunning{continue}
   if state.Stream=="observations"{for i:=range captureStats.Interfaces{captureStats.Interfaces[i].KernelStatisticsStatus=capture.KernelStatsUnavailable}}
   if state.Stream=="conntrack"{connStats.Enabled=false}
   if state.Stream=="identity"{identityStats.Enabled=false}
  }
  return health.Write(healthhistory.Report{Capture:captureStats,Conntrack:connStats,Identity:identityStats,ProducerLifecycle:states,
   ExpectedIntervalSeconds:c.HealthIntervalSeconds,Final:final,ObservedAt:time.Now().UTC(),RecordType:healthhistory.RecordType,SchemaVersion:healthhistory.SchemaVersion,
   Storage:healthhistory.Storage{Enabled:true,Stats:lanes["observations"].store.Stats()}})
 }
 healthDone:=make(chan struct{})
 go func(){
  defer close(healthDone)
  lifecycle.set("health",healthhistory.ProducerRunning)
  defer lifecycle.set("health",healthhistory.ProducerStopped)
  emit:=func()bool{
   if err:=writeHealth(false);err!=nil{
    if errors.Is(err,storage.ErrAdmissionTimeout)||errors.Is(err,sender.ErrSpoolCapacity)||errors.Is(err,sender.ErrVolumeCapacity){warning("health",err);return true}
    lifecycle.set("health",healthhistory.ProducerFailed);report("health",err);stops["health"]();return false
   }
   return true
  }
  tick:=time.NewTicker(seconds(c.HealthIntervalSeconds));defer tick.Stop()
  if !emit(){return}
  for{select{
  case <-contexts["health"].Done():return
  case <-tick.C:if !emit(){return}
  }}
 }()
 <-ctx.Done()
 for _,cancel:=range stops{cancel()}
 producers.Wait();<-healthDone;maintenance.Wait()
 report("health final",writeHealth(true))
 for _,name:=range c.enabledStreams(){
  st:=lanes[name].store.PressureStats()
  fmt.Fprintf(diagnostics,"PATHFINDER_PRODUCER_PRESSURE stream=%s retries=%d expired=%d\n",name,st.Retries,st.Expired)
 }
 return errors.Join(allErr,conn.Close(),ident.Close(),health.Close(),cleanup())
}
