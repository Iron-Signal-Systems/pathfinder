//go:build linux || freebsd || darwin

package main

import(
 "context"
 "crypto/x509"
 "encoding/json"
 "errors"
 "flag"
 "fmt"
 "io"
 "os"
 "os/signal"
 "path/filepath"
 "syscall"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/sender"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/managedprofile"
)

func readCredential(path string,private bool)([]byte,error){
 // Require a real, non-writable-by-others file and an explicit private
 // key owner. Reject aliases; no implicit host CA or key discovery.
 real,err:=filepath.EvalSymlinks(path);if err!=nil||real!=path{return nil,errors.New("unsafe credential path")}
 f,err:=os.OpenFile(path,os.O_RDONLY|syscall.O_NOFOLLOW,0);if err!=nil{return nil,err};defer f.Close()
 info,err:=f.Stat();if err!=nil{return nil,err}
 if !info.Mode().IsRegular()||info.Size()<1||info.Size()>1<<20||info.Mode().Perm()&0022!=0{return nil,errors.New("unsafe credential file")}
 if private{
  st,ok:=info.Sys().(*syscall.Stat_t)
  if !ok||int(st.Uid)!=os.Geteuid()||info.Mode().Perm()&0077!=0{return nil,errors.New("private key must be owned by sender and inaccessible to group/other")}
 }
 b,err:=io.ReadAll(io.LimitReader(f,(1<<20)+1))
 if err!=nil{return nil,err}
 if int64(len(b))!=info.Size(){return nil,errors.New("credential file changed")}
 return b,nil
}
func validateLeaf(leaf *x509.Certificate,uri string,now time.Time)error{
 if leaf==nil||leaf.IsCA||now.Before(leaf.NotBefore)||!now.Before(leaf.NotAfter){return errors.New("invalid or expired sender client certificate")}
 if len(leaf.URIs)!=1||leaf.URIs[0].String()!=uri{return errors.New("sender client URI SAN mismatch")}
 for _,eku:=range leaf.ExtKeyUsage{if eku==x509.ExtKeyUsageClientAuth{return nil}}
 return errors.New("sender certificate requires explicit client authentication EKU")
}
func privateDirectory(path string)error{
 real,err:=filepath.EvalSymlinks(path);if err!=nil||real!=path{return errors.New("unsafe custody directory")}
 i,err:=os.Lstat(path);if err!=nil{return err}
 if !i.IsDir()||i.Mode().Perm()&0077!=0{return errors.New("custody directory must be private and real")}
 return nil
}
func run(args []string)error{
 flags:=flag.NewFlagSet("pathfinder-sender",flag.ContinueOnError)
 path:=flags.String("config","","sender JSON configuration")
 expectedRoot:=flags.String("expected-root","","require exact managed custody root")
 importCRL:=flags.String("import-crl-checkpoint","","offline import of an authenticated advancing CRL checkpoint; no custody or network")
 check:=flags.Bool("check-config",false,"validate config and credentials without opening custody or network")
 migrate:=flags.Bool("migrate-container-pool",false,"offline resumable legacy pool conversion; no network or producer stop")
 enableWireless:=flags.Bool("enable-wireless-bulk",false,"explicit candidate wireless bulk delivery")
 enableV7:=flags.Bool("enable-v7-bulk",false,"explicitly authorize V7 bulk delivery to a compatible receiver")
 producerPath:=flags.String("producer-config","","compare shared settings with managed producer configuration")
 if err:=flags.Parse(args);err!=nil{return err}
 if *path==""||flags.NArg()!=0{return errors.New("pathfinder-sender requires --config")}
 c,err:=loadConfig(*path);if err!=nil{return err}
 if (c.observationVersion()==sender.CandidateObservationVersion)!=*enableV7{return errors.New("V7 requires explicit --enable-v7-bulk; V6 must not use it")}
 if c.WirelessAdmission!=*enableWireless{return errors.New("wireless admission requires matching explicit --enable-wireless-bulk")}
 if *enableWireless&&!*enableV7{return errors.New("wireless bulk requires V7 bulk")}
 if *enableV7&&(*producerPath==""||*expectedRoot==""||*migrate){return errors.New("V7 requires explicit producer configuration and expected root; no legacy migration")}
 if *migrate&&(*check||c.BulkBytes==0){return errors.New("migration requires bulk configuration and excludes check-config")}
 if *expectedRoot!=""&&c.Root!=*expectedRoot{return errors.New("managed custody root differs from installation policy")}
 host,err:=os.Hostname();if err!=nil||host!=c.SensorID{return errors.New("sender sensor ID must match current hostname")}
 if *producerPath!=""{if err=verifyProducerConfig(c,*producerPath);err!=nil{return err}}
 if *importCRL!=""{
  if *check||*migrate||!validPath(*importCRL)||*importCRL==c.CRLCheckpoint||*expectedRoot==""||*producerPath==""{return errors.New("invalid offline CRL import policy")}
  raw,err:=readCredential(*importCRL,true);if err!=nil{return err}
  generation,err:=loadGeneration(c,raw);if err!=nil{return err};defer generation.close()
  if err=checkpointCRL(c.CRLCheckpoint,generation,false);err!=nil{return err}
  fmt.Fprintln(os.Stderr,"PATHFINDER_CRL_HANDOVER_PASS network=false custody=false")
  return nil
 }
 client:=&credentialManager{config:c,checkOnly:*check}
 if !*migrate{if err=client.refresh();err!=nil{
  if *check||c.CRLSourceURL==""{return err}
  fmt.Fprintln(os.Stderr,"PATHFINDER_SENDER_PKI_SUSPENDED: awaiting current signed CRL or credentials")
 }};defer client.Close()
 if *check{fmt.Fprintln(os.Stderr,"PATHFINDER_SENDER_CONFIG_PASS network=false custody=false");return nil}
 // Existing managed producer directories must be initialized first. No
 // legacy ring adoption, active-writer ownership, or capture sockets.
 for _,p:=range []string{c.Root,filepath.Join(c.Root,"volume"),filepath.Join(c.Root,"active"),filepath.Join(c.Root,"release")}{
  if err=privateDirectory(p);err!=nil{return err}
 }
 entries,err:=os.ReadDir(c.Root);if err!=nil{return err}
 for _,e:=range entries{
  switch e.Name(){case "volume","active","release","pool":if !e.IsDir(){return errors.New("unsafe custody entry")}
  default:return errors.New("unexpected managed root entry")}
 }
 if c.WirelessAdmission{if err:=managedprofile.CheckCandidateCustody(c.Root,c.ReleaseBytes);err!=nil{return err}}else if err:=managedprofile.CheckCustody(c.Root,c.ReleaseBytes);err!=nil{return err}
 budget,err:=sender.OpenVolumeBudget(filepath.Join(c.Root,"volume"),c.MinFreeBytes,c.SettlementReserveBytes);if err!=nil{return err}
 var lanes []*sender.ReleaseSpool
 for _,stream:=range c.enabledStreams(){
  release:=filepath.Join(c.Root,"release",stream);active:=filepath.Join(c.Root,"active",stream)
  if err=privateDirectory(release);err!=nil{return err}
  if err=privateDirectory(active);err!=nil{return err}
  v:="1";if stream=="observations"{v=c.observationVersion()}else if stream=="health"{v="2"}
  s,err:=sender.OpenReleaseSpoolWithBudget(release,c.SensorID,stream,v,c.ReleaseBytes[stream],budget);if err!=nil{return err}
  if err=s.VerifyManagedOrigin(active);err!=nil{return err}
  lanes=append(lanes,s)
 }
 ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop()
 poolRoot:=filepath.Join(c.Root,"pool")
 if *migrate{
  fmt.Fprintln(os.Stderr,"PATHFINDER_CONTAINER_MIGRATION_START")
  progress,err:=sender.MigrateContainerPool(ctx,poolRoot,c.PoolBytes,c.BulkBytes,budget,c.SensorID,func(p sender.MigrationProgress){
   fmt.Fprintf(os.Stderr,"PATHFINDER_CONTAINER_MIGRATION_PROGRESS members=%d receipts=%d containers=%d encoded_bytes=%d records=%d\n",p.PendingMembers,p.LegacyReceipts,p.Containers,p.EncodedBytes,p.Records)
  })
  if err!=nil{return err}
  fmt.Fprintf(os.Stderr,"PATHFINDER_CONTAINER_MIGRATION_PASS members=%d receipts=%d containers=%d encoded_bytes=%d records=%d\n",progress.PendingMembers,progress.LegacyReceipts,progress.Containers,progress.EncodedBytes,progress.Records)
  return nil
 }
 recoveryStarted:=time.Now()
 var p *sender.Pool
 var containers *sender.ContainerPool
 if c.BulkBytes!=0{
  fmt.Fprintln(os.Stderr,"PATHFINDER_SENDER_RECOVERY_START mode=durable_container")
  containers,err=sender.OpenVersionedContainerPool(poolRoot,c.PoolBytes,c.BulkBytes,budget,c.SensorID,c.observationVersion(),c.WirelessAdmission)
  if err!=nil{return err}
  fmt.Fprintf(os.Stderr,"PATHFINDER_SENDER_RECOVERY_PASS mode=durable_container elapsed_ms=%d pending_payload_reads=0\n",time.Since(recoveryStarted).Milliseconds())
 }else{
  p,err=sender.OpenPoolWithBudget(poolRoot,c.PoolBytes,budget)
  if err==nil{err=p.VerifyManagedPoolSensor(c.SensorID)}
  if err!=nil{if p!=nil{return errors.Join(err,p.Close())};return err}
 }
 pkiCtx,pkiStop:=context.WithCancel(ctx)
 pkiDone:=make(chan struct{})
 go func(){defer close(pkiDone);client.maintain(pkiCtx)}()
 enc:=json.NewEncoder(os.Stdout)
 serviceConfig:=sender.ServiceConfig{
  Delivery:sender.DeliveryConfig{BulkBytes:c.BulkBytes,Workers:c.Workers,PollInterval:secs(c.PollSeconds),RetryBackoff:secs(c.RetrySeconds),TransferTimeout:secs(c.TimeoutSeconds)},
  Rollover:sender.RolloverConfig{Interval:secs(c.RolloverSeconds),MaxReleasesPerIteration:c.MaxReleases,MaxReceiptsPerIteration:c.MaxReceipts},
  HealthInterval:secs(c.HealthSeconds),Backlog:c.backlogPolicy(),Emit:func(st sender.ServiceStatus)error{
   return enc.Encode(struct{sender.ServiceStatus; PKI credentialStatus `json:"pki"`}{st,client.status()})
  },
 }
 if containers!=nil{err=containers.RunContainerService(ctx,serviceConfig,client,lanes...)}else{err=p.RunService(ctx,serviceConfig,client,lanes...)}
 pkiStop();<-pkiDone
 if containers!=nil{return errors.Join(err,containers.Close())}
 return errors.Join(err,p.Close())
}
func main(){if err:=run(os.Args[1:]);err!=nil{fmt.Fprintf(os.Stderr,"PATHFINDER_SENDER_FAILED: %v\n",err);os.Exit(1)}}
