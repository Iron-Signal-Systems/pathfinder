package main

import(
 "context"
 "encoding/hex"
 "encoding/json"
 "errors"
 "flag"
 "fmt"
 "os"
 "os/signal"
 "syscall"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/publisher"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/projection"
)
func run()error{
 path:=flag.String("config","","publisher configuration")
 mode:=flag.String("mode","run","run, check, initialize, public-key, or keygen")
 seed:=flag.String("seed-file","","new private signing seed for keygen only")
 flag.Parse()
 if *mode=="keygen"{
  if *seed==""||*path!=""||flag.NArg()!=0||os.Geteuid()==0{return errors.New("keygen requires signing identity and new seed path only")}
  pub,e:=projection.CreateSeed(*seed);if e!=nil{return e};fmt.Println(pub);return nil
 }
 if *seed!=""||*path==""||flag.NArg()!=0{return errors.New("publisher configuration required")}
 st,e:=os.Lstat(*path);if e!=nil||!st.Mode().IsRegular()||st.Mode().Perm()&0022!=0{return errors.New("unsafe publisher configuration")}
 f,e:=os.Open(*path);if e!=nil{return e};info,e:=f.Stat();if e!=nil||!os.SameFile(st,info){f.Close();return errors.New("publisher configuration replaced")}
 c,e:=publisher.DecodeServiceConfig(f);f.Close();if e!=nil{return e}
 if os.Geteuid()==0{return errors.New("publisher must run under dedicated unprivileged identity")}
 sup,key,e:=c.Supervisor();if e!=nil{return e}
 switch *mode{
 case "public-key":fmt.Println(hex.EncodeToString(sup.Binding.PublicKey));return nil
 case "initialize":
  entries,e:=os.ReadDir(c.CompletedDir);if e!=nil{return e};if len(entries)!=0{return errors.New("completed custody exists; owner recovery required")}
  for _,name:=range []string{"active.batch","accepted.ack"}{dir:=c.PendingDir;if name=="accepted.ack"{dir=c.AckDir};if _,e=os.Lstat(dir+"/"+name);!errors.Is(e,os.ErrNotExist){return errors.New("existing custody requires owner recovery")}}
  return sup.Initialize()
 case "check","run":
 default:return errors.New("invalid publisher mode")
 }
 if _,e=sup.Load();e!=nil{return e}
 ctx,stop:=signal.NotifyContext(context.Background(),syscall.SIGINT,syscall.SIGTERM);defer stop()
 db,e:=c.ConnectService(ctx);if e!=nil{return e};defer db.Close()
 if *mode=="check"{fmt.Println("OPTIC_PUBLISHER_CONFIG_PASS");return nil}
 discovery:=&publisher.Discovery{Root:c.RetiredDir};defer discovery.Close()
 exporter:=publisher.Exporter{DB:db,DatabaseName:c.Database,Role:publisher.LoginName,Key:key}
 delivery:=publisher.Delivery{Supervisor:sup,Discovery:discovery,AckDir:c.AckDir,CompletedDir:c.CompletedDir,MaxRecords:c.MaxRecords,ScanLimit:c.ScanLimit,MaxSequence:c.MaxSequence,Export:exporter.Window}
 log:=json.NewEncoder(os.Stdout)
 last:=""
 for ctx.Err()==nil{
  q,cancel:=context.WithTimeout(ctx,time.Duration(c.TimeoutSeconds)*time.Second)
  state,e:=delivery.Step(q);cancel()
  if ctx.Err()!=nil{break}
  if e!=nil{_ = log.Encode(map[string]any{"state":"PUBLISHER_BLOCKED","error":e.Error()});return e}
  if state!=last||state=="STAGED"||state=="ACKNOWLEDGED"||state=="BATCH_COMPLETE"{_ = log.Encode(map[string]any{"state":state});last=state}
  if state=="STAGED"||state=="ACKNOWLEDGED"||state=="BATCH_COMPLETE"{continue}
  timer:=time.NewTimer(time.Duration(c.PollSeconds)*time.Second)
  select{case <-ctx.Done():timer.Stop();case <-timer.C:}
 }
 return nil
}
func main(){if e:=run();e!=nil{fmt.Fprintln(os.Stderr,"OPTIC_PUBLISHER_FAILED:",e);os.Exit(1)}}
