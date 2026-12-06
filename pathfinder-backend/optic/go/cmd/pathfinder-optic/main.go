// pathfinder-optic runs the unprivileged acquisition service. Provider
// activation is intentionally unavailable until compiled adapters arrive.
package main

import (
 "context"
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
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/source"
)

func main(){if e:=run();e!=nil{fmt.Fprintln(os.Stderr,"OPTIC:",e);os.Exit(1)}}
func run()error{
 foundation:=flag.String("foundation","","foundation JSON path")
 runtimePath:=flag.String("runtime","","runtime JSON path")
 check:=flag.Bool("check-config",false,"validate configuration only; no database or acquisition")
 flag.Parse();if flag.NArg()!=0||*foundation==""||*runtimePath==""{return errors.New("foundation and runtime configuration paths required")}
 f,e:=os.Open(*foundation);if e!=nil{return e};fc,e:=config.Decode(f);f.Close();if e!=nil{return e}
 file,e:=os.Open(*runtimePath);if e!=nil{return e}
 // No live source adapter is compiled in this development slice. The
 // allowlist must be established by provider code, not supplied as input.
 adapters:=[]source.Adapter{}
 rc,e:=config.DecodeRuntime(file,fc,adapters);file.Close();if e!=nil{return e}
 if *check{fmt.Println("OPTIC_CONFIGURATION=VALID");return nil}
 if os.Geteuid()==0{return errors.New("OPTIC runtime must not run as root")}
 ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop()
 for _,d:=range []string{rc.LockDir,rc.ReceiptDir,rc.StagingDir,rc.ArtifactDir}{st,e:=os.Lstat(d);if e!=nil{return e};if !st.IsDir()||st.Mode().Perm()&0077!=0{return errors.New("OPTIC runtime directories must be private")}}
 b,e:=budget.New(budget.Limits{ParentBytes:fc.Storage.QuotaGiB<<30,StagingBytes:fc.Storage.StagingGiB<<30,ArtifactBytes:fc.Storage.ArtifactsGiB<<30,PoolReserveBytes:fc.Storage.RecoveryGiB<<30,CriticalPercent:fc.Storage.CriticalPercent,MaxSampleAge:time.Duration(rc.SampleMaxAgeSeconds)*time.Second});if e!=nil{return e}
 timeout:=time.Duration(rc.JournalTimeoutSeconds)*time.Second
 db,e:=pgjournal.Connect(ctx,rc.SocketDir,rc.SocketPort,fc.Workers.Database.Max,timeout);if e!=nil{return e};defer db.Close()
 j:=pgjournal.Journal{DB:db}
 key,e:=rc.PublicKey();if e!=nil{return e}
 reader:=resourcewire.Reader{Dir:rc.SampleDir,Scope:rc.Scope,Key:key,MaxAge:time.Duration(rc.SampleMaxAgeSeconds)*time.Second}
 read:=func(ctx context.Context)(hostsample.Reading,error){
  v,e:=reader.Read(ctx);if e!=nil{return hostsample.Reading{},e}
  if v.Parent.Quota!=fc.Storage.QuotaGiB<<30||v.Staging.Quota!=fc.Storage.StagingGiB<<30||v.Artifacts.Quota!=fc.Storage.ArtifactsGiB<<30||v.Database.Quota!=fc.Storage.DatabaseGiB<<30{return hostsample.Reading{},errors.New("signed resource quotas differ from foundation")}
  return v,nil
 }
 runner:=acquisition.Runner{Budget:b,Store:custody.Store{StagingDir:rc.StagingDir,ArtifactDir:rc.ArtifactDir,ZstdPath:rc.ZstdPath,Level:rc.ZstdLevel},Journal:j,Receipts:acquisition.ReceiptStore{Dir:rc.ReceiptDir},Approve:j.Approve,OperationTimeout:time.Duration(rc.OperationTimeoutSeconds)*time.Second,JournalTimeout:timeout,StoredLimit:rc.StoredLimitBytes,OverheadBytes:rc.OverheadBytes}
 log:=json.NewEncoder(os.Stdout)
 // Compiled provider parser profiles will populate this registry in the next slice.
 parsers:=map[string]processing.Parser{}
 d:=dispatch.Dispatcher{Config:dispatch.Config{Limits:processing.Limits{MaxRecordBytes:1<<20,MaxBatchRecords:fc.Processing.MaxBatchRecords,MaxBatchBytes:fc.Processing.MaxBatchMiB<<20,MaxRecords:int64(rc.ProcessingMaxJobRecords),MaxArtifactBytes:1<<30},Timeout:time.Duration(fc.Processing.OperationTimeoutSeconds)*time.Second,JournalTimeout:timeout,Retry:time.Duration(rc.ProcessingRetrySeconds)*time.Second,MaxAttempts:rc.ProcessingMaxAttempts,MaxJobRecords:rc.ProcessingMaxJobRecords,MaxJobPayloadBytes:int64(rc.ProcessingMaxJobMiB)<<20},Store:runner.Store,Journal:pgjournal.DispatchJournal{DB:db},Parsers:parsers}
 var steps []engine.ProcessStep
 if len(parsers)>0{steps=append(steps,func(ctx context.Context,v hostsample.Reading)(bool,error){
  reserve:=int64(rc.ProcessingReserveMiB)<<20
  poolReserve:=fc.Storage.RecoveryGiB<<30
  if v.Database.Available<reserve||v.Parent.Available<reserve||v.Pool.Available<poolReserve+reserve{return false,nil}
  result,did,err:=d.Step(ctx);if did{_ = log.Encode(result)};return did,err
 })}
 report,e:=engine.Run(ctx,rc.Engine(fc),runner,rc.Collections,adapters,read,func(v engine.Event){_ = log.Encode(v)},steps...)
 _ = log.Encode(report)
 return e
}
