// Package engine runs the bounded OPTIC acquisition coordinator. PostgreSQL
// owns durable deadlines; the in-memory scheduler only leases dispatch.
package engine

import (
 "context"
 "errors"
 "fmt"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/acquisition"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/hostsample"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/pressure"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/scheduler"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/source"
)
type Config struct{
 LockDir string
 Pressure pressure.Config
 SampleInterval, SampleTimeout, RecoveryTimeout, ScheduleTimeout time.Duration
 MaxReceiptEntries int
}
// ProcessStep runs at most one bounded processing job while acquisition is quiescent.
type ProcessStep func(context.Context,hostsample.Reading)(bool,error)
type ReadSample func(context.Context)(hostsample.Reading,error)
type Report struct{
 Recovery acquisition.RecoveryReport
 Registered, Failed, Deferred, Blocked int64
}
// Event is a bounded, structured status update. The observer must not block,
// panic, or mutate runtime inputs. No source payload or credentials are sent.
type Event struct{Collection,State string; AttemptID [16]byte; Workers int}
type Observe func(Event)

type job struct{ collection source.Collection; adapter source.Adapter }
type completion struct{ lease scheduler.Lease; result acquisition.Result; err error }
type execute func(context.Context,source.Collection,source.Adapter)(acquisition.Result,error)
type scheduleRead func(context.Context,source.Collection)(acquisition.ScheduleState,error)

func validConfig(c Config)bool{
 return c.SampleInterval>=time.Second&&c.SampleInterval<=time.Minute&&c.SampleTimeout>0&&c.SampleTimeout<=c.SampleInterval&&c.Pressure.MaxAge>=c.SampleInterval&&c.Pressure.MaxAge<=5*time.Minute&&c.RecoveryTimeout>0&&c.RecoveryTimeout<=time.Hour&&c.ScheduleTimeout>0&&c.ScheduleTimeout<=time.Minute&&c.MaxReceiptEntries>=1&&c.MaxReceiptEntries<=65536
}

// Run requires a trusted sample reader (the signed host handoff is one such
// reader). It holds local ownership across recovery, execution and shutdown.
// The installer must exclude other writers and provision hard host limits.
func Run(ctx context.Context,c Config,runner acquisition.Runner,collections []source.Collection,adapters []source.Adapter,read ReadSample,observe Observe,processing ...ProcessStep)(Report,error){
 var report Report
 if !validConfig(c)||runner.Budget==nil||read==nil||runner.Receipts.Dir==c.LockDir{return report,errors.New("invalid acquisition runtime configuration")}
 j,ok:=runner.Journal.(acquisition.RecoveryJournal);if !ok{return report,errors.New("durable recovery journal required")}
 if _,err:=pressure.New(c.Pressure);err!=nil{return report,err}
 lock,err:=acquireLock(c.LockDir);if err!=nil{return report,err};defer lock.Close()
 runner.Budget.Pause(true)
 recoveryCtx,cancel:=context.WithTimeout(ctx,c.RecoveryTimeout)
 report.Recovery,err=acquisition.Recover(recoveryCtx,runner.Receipts,runner.Store,j,collections,adapters,c.MaxReceiptEntries)
 cancel();if err!=nil{return report,err}
 s,err:=scheduler.New(report.Recovery.Ready,c.Pressure.MaxWorkers);if err!=nil{return report,err}
 jobs:=map[string]job{};byAdapter:=map[string]source.Adapter{}
 for _,a:=range adapters{byAdapter[a.Key]=a}
 for _,v:=range collections{if v.Enabled{jobs[v.Provider+"/"+v.Key]=job{v,byAdapter[v.Adapter]}}}
 return loop(ctx,c,runner,s,jobs,read,runner.Run,j.Schedule,observe,report,processing...)
}

func loop(ctx context.Context,c Config,runner acquisition.Runner,s *scheduler.Scheduler,jobs map[string]job,read ReadSample,run execute,schedule scheduleRead,observe Observe,report Report,processing ...ProcessStep)(Report,error){
 if len(processing)>1{return report,errors.New("only one shared processing coordinator permitted")}
 var process ProcessStep;if len(processing)==1{process=processing[0]}
 lastProcessed:=false
 controller,err:=pressure.New(c.Pressure);if err!=nil{return report,err}
 workCtx,cancelWork:=context.WithCancel(ctx);defer cancelWork()
 completions:=make(chan completion,c.Pressure.MaxWorkers)
 ticker:=time.NewTicker(c.SampleInterval);defer ticker.Stop()
 running:=0;workers:=0
 // A storage sample must be taken after startup recovery or the last drain,
 // not while the previous acquisition's files could still be changing.
 drainedAt:=time.Now();var budgetAt,lastSample time.Time
 healthy:=false;stopping:=false
 var terminalErr error
 emit:=func(e Event){if observe!=nil{observe(e)}}
 pause:=func(){healthy=false;workers=0;runner.Budget.Pause(true);_ = s.SetLimit(0)}
 defer func(){runner.Budget.Pause(true);_ = s.SetLimit(0)}()
 pause()
 refresh:=func(){
  if ctx.Err()!=nil{return}
  sc,stop:=context.WithTimeout(ctx,c.SampleTimeout)
  reading,e:=read(sc);stop();now:=time.Now()
  at:=reading.Pressure.At
  if e!=nil||at.IsZero()||!at.Equal(reading.Storage.At)||at.After(now)||now.Sub(at)>c.Pressure.MaxAge||at.Before(lastSample){
   controller.Evaluate(now,pressure.Sample{});pause();emit(Event{State:"RESOURCE_UNVERIFIED"});return
  }
  if at.Equal(lastSample){return}
  lastSample=at
  reading.Pressure.Pending=running>0||s.Pending(now)||process!=nil
  decision:=controller.Evaluate(now,reading.Pressure);workers=decision.Workers
  if running==0&&at.After(drainedAt){
   if e=reading.RefreshBudget(runner.Budget);e!=nil{pause();emit(Event{State:"STORAGE_SAMPLE_REJECTED"});return}
   budgetAt=at
  }
  // Processing and acquisition use the same pressure observations and never
  // overlap in the initial integration. Alternate when both have work.
  if process!=nil&&running>0{pause();return}
  if process!=nil&&running==0&&at.After(drainedAt)&&decision.Workers>0&&decision.Reason=="HEALTHY"&&(!lastProcessed||!s.Pending(now)){
   runner.Budget.Pause(true);_ = s.SetLimit(0)
   did,err:=process(ctx,reading)
   if err!=nil{emit(Event{State:"PROCESSING_STEP_UNRESOLVED"})}
   if did||err!=nil{lastProcessed=true;drainedAt=time.Now();pause();return}
  }
  lastProcessed=false
  healthy=workers>0&&!budgetAt.IsZero()&&now.Sub(budgetAt)<=c.Pressure.MaxAge
  if !healthy{runner.Budget.Pause(true);_ = s.SetLimit(0)}else{runner.Budget.Pause(false);_ = s.SetLimit(workers)}
  emit(Event{State:decision.Reason,Workers:workers})
 }
 dispatch:=func(){
  now:=time.Now()
  if stopping||ctx.Err()!=nil||!healthy{return}
  if now.Sub(lastSample)>c.Pressure.MaxAge||now.Sub(budgetAt)>c.Pressure.MaxAge{pause();return}
  for _,lease:=range s.Take(now){
   j,ok:=jobs[lease.Key];if !ok{_ = s.Resolve(lease,time.Time{});report.Blocked++;emit(Event{Collection:lease.Key,State:"COLLECTION_NOT_CONFIGURED"});continue}
   running++
   go func(l scheduler.Lease,j job){v,e:=run(workCtx,j.collection,j.adapter);completions<-completion{l,v,e}}(lease,j)
  }
 }
 refresh()
 done:=ctx.Done()
 for{
  if stopping&&running==0{return report,terminalErr}
  dispatch()
  select{
  case <-done:
   stopping=true;done=nil;pause();cancelWork()
  case <-ticker.C:
   if !stopping{refresh()}
  case cpl:=<-completions:
   running--;if running==0{drainedAt=time.Now()}
   state:=cpl.result.State;var due time.Time
   if state==acquisition.NotAdmitted{
    report.Deferred++;due=time.Now().Add(c.SampleInterval)
   }else if (state==acquisition.Registered||state==acquisition.Failed)&&!cpl.result.ReceiptCleanupPending{
    if state==acquisition.Registered{report.Registered++}else{report.Failed++}
    // Do not invent deadlines or release an unresolved active slot.
    q,stop:=context.WithTimeout(context.WithoutCancel(ctx),c.ScheduleTimeout)
    next,e:=schedule(q,jobs[cpl.lease.Key].collection);stop()
    if e==nil&&!next.NextDue.IsZero()&&next.ActiveID==[16]byte{}{due=next.NextDue}else{state="SCHEDULE_UNVERIFIED";report.Blocked++}
   }else{report.Blocked++;state="RECONCILIATION_REQUIRED"}
   if e:=s.Resolve(cpl.lease,due);e!=nil{terminalErr=fmt.Errorf("scheduler resolution: %w",e);stopping=true;pause();cancelWork()}
   emit(Event{Collection:cpl.lease.Key,State:state,AttemptID:cpl.result.AttemptID})
  }
 }
}
