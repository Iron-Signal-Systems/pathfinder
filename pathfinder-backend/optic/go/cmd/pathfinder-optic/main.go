// pathfinder-optic runs the unprivileged acquisition and processing service.
package main

import (
 "context"
 "crypto/ed25519"
 "bytes"
 "encoding/hex"
 "io"
 "encoding/json"
 "errors"
 "flag"
 "fmt"
 "os"
 "os/signal"
 "syscall"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/acquisition"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/budget"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/config"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/custody"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/engine"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/dispatch"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/processing"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/hostsample"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/pgjournal"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/resourcewire"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/providers"
)

func main(){if e:=run();e!=nil{fmt.Fprintln(os.Stderr,"OPTIC:",e);os.Exit(1)}}
func run()error{
 foundation:=flag.String("foundation","","foundation JSON path")
 runtimePath:=flag.String("runtime","","runtime JSON path")
 check:=flag.Bool("check-config",false,"validate configuration only; no database or acquisition")
 flag.Parse();if flag.NArg()!=0||*foundation==""||*runtimePath==""{return errors.New("foundation and runtime configuration paths required")}
 f,e:=os.Open(*foundation);if e!=nil{return e};fc,e:=config.Decode(f);f.Close();if e!=nil{return e}
 file,e:=os.Open(*runtimePath);if e!=nil{return e}
 adapters:=providers.Adapters()
 rc,e:=config.DecodeRuntime(file,fc,adapters);file.Close();if e!=nil{return e}
 profiles,e:=providers.EnabledProfiles(rc.Collections);if e!=nil{return e}
 if *check{fmt.Println("OPTIC_CONFIGURATION=VALID");return nil}
 if os.Geteuid()==0{return errors.New("OPTIC runtime must not run as root")}
 ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop()
 for _,d:=range []string{rc.LockDir,rc.ReceiptDir,rc.StagingDir,rc.ArtifactDir}{st,e:=os.Lstat(d);if e!=nil{return e};if !st.IsDir()||st.Mode().Perm()&0077!=0{return errors.New("OPTIC runtime directories must be private")}}
 b,e:=budget.New(budget.Limits{ParentBytes:fc.Storage.QuotaGiB<<30,StagingBytes:fc.Storage.StagingGiB<<30,ArtifactBytes:fc.Storage.ArtifactsGiB<<30,PoolReserveBytes:fc.Storage.RecoveryGiB<<30,CriticalPercent:fc.Storage.CriticalPercent,MaxSampleAge:time.Duration(rc.SampleMaxAgeSeconds)*time.Second});if e!=nil{return e}
 timeout:=time.Duration(rc.JournalTimeoutSeconds)*time.Second
 db,e:=pgjournal.Connect(ctx,rc.SocketDir,rc.SocketPort,fc.Workers.Database.Max,timeout);if e!=nil{return e};defer db.Close()
 j:=pgjournal.Journal{DB:db}
 for _,c:=range rc.Collections{if c.Enabled{q,stop:=context.WithTimeout(ctx,timeout);e=j.Approve(q,c);stop();if e!=nil{return fmt.Errorf("provider %s/%s not approved: %w",c.Provider,c.Key,e)}}}
 key,e:=rc.PublicKey();if e!=nil{return e}
 reader:=resourcewire.Reader{Dir:rc.SampleDir,Scope:rc.Scope,Key:key,MaxAge:time.Duration(rc.SampleMaxAgeSeconds)*time.Second}
 read:=func(ctx context.Context)(hostsample.Reading,error){
  v,e:=reader.Read(ctx);if e!=nil{return hostsample.Reading{},e}
  if v.JailAccounting!=fc.Resources.RequireRacct{return hostsample.Reading{},errors.New("signed resource accounting mode differs from foundation")}
  if v.Parent.Quota!=fc.Storage.QuotaGiB<<30||v.Staging.Quota!=fc.Storage.StagingGiB<<30||v.Artifacts.Quota!=fc.Storage.ArtifactsGiB<<30||v.Database.Quota!=fc.Storage.DatabaseGiB<<30{return hostsample.Reading{},errors.New("signed resource quotas differ from foundation")}
  return v,nil
 }
 runner:=acquisition.Runner{Budget:b,Store:custody.Store{StagingDir:rc.StagingDir,ArtifactDir:rc.ArtifactDir,ZstdPath:rc.ZstdPath,Level:rc.ZstdLevel},Journal:j,Receipts:acquisition.ReceiptStore{Dir:rc.ReceiptDir},Approve:j.Approve,OperationTimeout:time.Duration(rc.OperationTimeoutSeconds)*time.Second,JournalTimeout:timeout,StoredLimit:rc.StoredLimitBytes,OverheadBytes:rc.OverheadBytes}
 log:=json.NewEncoder(os.Stdout)
 factories:=map[string]dispatch.MetadataFactory{}
 framers:=map[string]processing.Framer{}
 for _,profile:=range profiles{factories[profile]=providers.MetadataSession(profile);if profile==providers.KEVProfile{framers[profile]=processing.CSVFrame}}
 d:=dispatch.Dispatcher{Config:dispatch.Config{Limits:processing.Limits{MaxRecordBytes:1<<20,MaxBatchRecords:fc.Processing.MaxBatchRecords,MaxBatchBytes:fc.Processing.MaxBatchMiB<<20,MaxRecords:int64(rc.ProcessingMaxJobRecords),MaxArtifactBytes:1<<30},Timeout:time.Duration(fc.Processing.OperationTimeoutSeconds)*time.Second,JournalTimeout:timeout,Retry:time.Duration(rc.ProcessingRetrySeconds)*time.Second,MaxAttempts:rc.ProcessingMaxAttempts,MaxJobRecords:rc.ProcessingMaxJobRecords,MaxJobPayloadBytes:int64(rc.ProcessingMaxJobMiB)<<20},Store:runner.Store,Journal:pgjournal.DispatchJournal{DB:db},MetadataFactories:factories,Framers:framers}
 lifecycle:=pgjournal.LifecycleJournal{DB:db}
 var steps []engine.ProcessStep
 var projectionKey ed25519.PrivateKey
 if rc.Projection!=nil{
  projectionKey,e=loadAckKey(rc.Projection.AckKeyFile);if e!=nil{return e}
  if bytes.Equal(projectionKey.Public().(ed25519.PublicKey),key){return errors.New("projection acknowledgment key must differ from resource key")}
 }
 nextWork:=0
 var nextAssessment,nextMaintenance time.Time
 matchLimit:=rc.CorrelationMaxMatches;if matchLimit==0{matchLimit=100000}
 historyWork:=rc.HistoricalWorkBatch;if historyWork==0{historyWork=256}
 {steps=append(steps,func(ctx context.Context,v hostsample.Reading)(bool,error){
  reserve:=int64(rc.ProcessingReserveMiB)<<20
  poolReserve:=fc.Storage.RecoveryGiB<<30
  if v.Database.Available<reserve||v.Parent.Available<reserve||v.Pool.Available<poolReserve+reserve{return false,nil}
  // Share a single bounded processing slot. An unavailable projection
  // never prevents provider work. Alternate when both have work.
  project:=func()(bool,error){
   if rc.Projection==nil{return false,nil}
   v:=rc.Projection
   q,cancel:=context.WithTimeout(ctx,timeout);defer cancel()
   result,did,e:=(pgjournal.ProjectionJournal{DB:db}).StepPending(q,pgjournal.ProjectionBinding{Authority:v.Authority,Scope:rc.Scope,Epoch:v.Epoch},v.PendingDir,v.AckDir,projectionKey)
   if e!=nil{_ = log.Encode(map[string]string{"State":"PROJECTION_UNRESOLVED"});return false,nil}
   if did{_ = log.Encode(map[string]any{"State":"PROJECTION_ACCEPTED","Sequence":result.Sequence,"Records":result.RecordCount})}
   return did,nil
  }
  correlate:=func()(bool,error){
   if rc.Projection==nil{return false,nil}
   v:=rc.Projection
   q,cancel:=context.WithTimeout(ctx,time.Duration(fc.Correlation.OperationTimeoutSeconds)*time.Second);defer cancel()
   n:=min(fc.Correlation.BatchRecords,4096)
   result,did,e:=(pgjournal.NetworkCorrelationJournal{DB:db}).Incremental(q,pgjournal.ProjectionBinding{Authority:v.Authority,Scope:rc.Scope,Epoch:v.Epoch},n,matchLimit)
   if e!=nil{_ = log.Encode(map[string]string{"State":"INCREMENTAL_CORRELATION_UNRESOLVED"});return false,e}
   if did{_ = log.Encode(map[string]any{"State":"INCREMENTAL_CORRELATED","Receipt":result})}
   return did,nil
  }
  provider:=func()(bool,error){
   if len(factories)==0{return false,nil}
   q,cancel:=context.WithTimeout(ctx,timeout)
   life,did,err:=lifecycle.Step(q,profiles,rc.ProcessingMaxJobRecords)
   cancel()
   if did{_ = log.Encode(life)}
   if did||err!=nil{return did,err}
   result,did,err:=d.Step(ctx);if did{_ = log.Encode(result)};return did,err
  }
  historical:=func()(bool,error){
   if rc.Projection==nil{return false,nil}
   v:=rc.Projection
   q,cancel:=context.WithTimeout(ctx,time.Duration(fc.Correlation.OperationTimeoutSeconds)*time.Second);defer cancel()
   result,did,e:=(pgjournal.NetworkCorrelationJournal{DB:db}).Historical(q,pgjournal.ProjectionBinding{Authority:v.Authority,Scope:rc.Scope,Epoch:v.Epoch},min(fc.Correlation.BatchRecords,4096),matchLimit,historyWork,*fc.Correlation.LookbackDays)
   if e!=nil{_ = log.Encode(map[string]string{"State":"HISTORICAL_CORRELATION_UNRESOLVED"});return false,e}
   if did{_ = log.Encode(map[string]any{"State":"HISTORICAL_CORRELATED","Receipt":result})}
   return did,nil
  }
  assess:=func()(bool,error){
   if rc.Projection==nil||time.Now().Before(nextAssessment){return false,nil}
   v:=rc.Projection
   q,cancel:=context.WithTimeout(ctx,timeout);defer cancel()
   count,did,e:=(pgjournal.AssessmentJournal{DB:db}).Step(q,pgjournal.ProjectionBinding{Authority:v.Authority,Scope:rc.Scope,Epoch:v.Epoch},min(fc.Correlation.BatchRecords,4096))
   if e!=nil{return false,e}
   if did{_ = log.Encode(map[string]any{"State":"EVIDENCE_ASSESSED","Records":count})}else{nextAssessment=time.Now().Add(time.Duration(fc.Assessment.RefreshSeconds)*time.Second)}
   return did,nil
  }
  findings:=func()(bool,error){
   if rc.Projection==nil{return false,nil}
   v:=rc.Projection
   q,cancel:=context.WithTimeout(ctx,timeout);defer cancel()
   result,did,e:=(pgjournal.AssessmentJournal{DB:db}).Aggregate(q,pgjournal.ProjectionBinding{Authority:v.Authority,Scope:rc.Scope,Epoch:v.Epoch},min(fc.Correlation.BatchRecords,4096),fc.Assessment.GroupingHours)
   if did{_ = log.Encode(map[string]any{"State":"FINDINGS_AGGREGATED","Receipt":result})}
   return did,e
  }
  maintain:=func()(bool,error){
   if time.Now().Before(nextMaintenance){return false,nil}
   q,cancel:=context.WithTimeout(ctx,timeout);defer cancel()
   m:=pgjournal.MaintenanceJournal{DB:db}
   // One bounded operation, rotating with the other work. Reclamation
   // keeps receipts and never removes pending/active processing.
   if rc.Projection!=nil&&fc.RetentionDays.Observations>0{
    v:=rc.Projection
    result,did,e:=m.Expire(q,pgjournal.ProjectionBinding{Authority:v.Authority,Scope:rc.Scope,Epoch:v.Epoch},fc.RetentionDays.Observations)
    if did{_ = log.Encode(map[string]any{"State":"PROJECTION_EXPIRED","Receipt":result})}
    if did||e!=nil{return did,e}
   }
   if rc.Projection!=nil{
    v:=rc.Projection
    result,did,e:=m.ExpireFinding(q,pgjournal.ProjectionBinding{Authority:v.Authority,Scope:rc.Scope,Epoch:v.Epoch},fc.RetentionDays.Assessments,min(fc.Correlation.BatchRecords,4096))
    if did{_ = log.Encode(map[string]any{"State":"FINDING_RETENTION","Receipt":result})}
    if did||e!=nil{return did,e}
   }
   result,did,e:=m.ReclaimStage(q,fc.RetentionDays.CompletedWork)
   if did{_ = log.Encode(map[string]any{"State":"STAGE_RECLAIMED","Receipt":result})}
   if did||e!=nil{return did,e}
   if rc.Projection!=nil{
    v:=rc.Projection
    compacted,did,e:=m.CompactHistoricalWork(q,pgjournal.ProjectionBinding{Authority:v.Authority,Scope:rc.Scope,Epoch:v.Epoch},fc.RetentionDays.CompletedWork)
    if did{_ = log.Encode(map[string]any{"State":"HISTORICAL_WORK_COMPACTED","Receipt":compacted})}
    if did||e!=nil{return did,e}
   }
   expired,did,e:=m.ExpireObsoleteAssertions(q,fc.RetentionDays.Assertions,min(fc.Correlation.BatchRecords,4096))
   if did{_ = log.Encode(map[string]any{"State":"OBSOLETE_ASSERTIONS_EXPIRED","Receipt":expired})}
   if did||e!=nil{return did,e}
   observables,did,e:=m.ReclaimObservableDictionary(q,min(fc.Correlation.BatchRecords,4096))
   if did{_ = log.Encode(map[string]any{"State":"OBSERVABLE_DICTIONARY_RECLAIMED","Receipt":observables})}
   if did||e!=nil{return did,e}
   sourceResult,did,e:=m.ReclaimSourceHistory(q,fc.RetentionDays.ProcessingHistory,min(fc.Correlation.BatchRecords,4096))
   if did{_ = log.Encode(map[string]any{"State":"SOURCE_HISTORY_RECLAIMED","Receipt":sourceResult})}
   if did||e!=nil{return did,e}
   artifactResult,did,e:=m.RetireArtifact(q,runner.Store,rc.ReceiptDir,fc.RetentionDays.SourceArtifacts)
   if did{_ = log.Encode(map[string]any{"State":"ARTIFACT_RETIREMENT","ArtifactID":artifactResult.ArtifactID,"Phase":artifactResult.State,"StoredBytes":artifactResult.Receipt.StoredBytes})}
   if !did&&e==nil{nextMaintenance=time.Now().Add(time.Duration(fc.Correlation.ObservationRefreshSeconds)*time.Second)}
   return did,e
  }
  work:=[]func()(bool,error){project,provider,correlate,historical,assess,findings,maintain}
  for i:=0;i<len(work);i++{
   index:=(nextWork+i)%len(work)
   did,e:=work[index]()
   if did||e!=nil{nextWork=(index+1)%len(work);return did,e}
  }
  return false,nil
 })}
 report,e:=engine.Run(ctx,rc.Engine(fc),runner,rc.Collections,adapters,read,func(v engine.Event){_ = log.Encode(v)},steps...)
 _ = log.Encode(report)
 return e
}

func loadAckKey(path string)(ed25519.PrivateKey,error){
 before,e:=os.Lstat(path);if e!=nil{return nil,e}
 if !before.Mode().IsRegular()||before.Mode().Perm()!=0600||before.Size()!=64{return nil,errors.New("invalid projection acknowledgment seed file")}
 f,e:=os.Open(path);if e!=nil{return nil,e};defer f.Close()
 info,e:=f.Stat();if e!=nil||!os.SameFile(before,info){return nil,errors.New("acknowledgment seed replaced")}
 raw,e:=io.ReadAll(io.LimitReader(f,65));if e!=nil||len(raw)!=64{return nil,errors.New("invalid acknowledgment seed length")}
 seed,e:=hex.DecodeString(string(raw));if e!=nil||len(seed)!=ed25519.SeedSize||hex.EncodeToString(seed)!=string(raw)||bytes.Equal(seed,make([]byte,ed25519.SeedSize)){return nil,errors.New("invalid acknowledgment seed")}
 return ed25519.NewKeyFromSeed(seed),nil
}
