// SoR-local development maintenance command. Never activated by install.
package main

import (
 "context"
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

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/retention"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/jackc/pgx/v5"
)

func configBytes(path string)([]byte,error){
 if !filepath.IsAbs(path)||filepath.Clean(path)!=path{return nil,errors.New("absolute canonical config path required")}
 resolved,e:=filepath.EvalSymlinks(path);if e!=nil||resolved!=path{return nil,errors.New("config path must not contain symlinks")}
 f,e:=os.Open(path);if e!=nil{return nil,e};defer f.Close()
 i,e:=f.Stat();if e!=nil{return nil,e}
 st,ok:=i.Sys().(*syscall.Stat_t)
 if !ok||st.Uid!=0||!i.Mode().IsRegular()||i.Mode().Perm()&0022!=0||i.Size()<1||i.Size()>16384{return nil,errors.New("root-controlled regular configuration required")}
 b,e:=io.ReadAll(io.LimitReader(f,16385));if e!=nil{return nil,e}
 if len(b)>16384{return nil,errors.New("oversize maintenance config")}
 return b,nil
}

func run()error{
 file:=flag.String("config","","absolute root-controlled SoR maintenance JSON")
 once:=flag.Bool("once",false,"perform one bounded maintenance pass")
 authorize:=flag.String("authorization","","explicit development activation")
 wireless:=flag.Bool("wireless-candidate",false,"isolated wireless-only maintenance profile")
 sharedWireless:=flag.Bool("development-wireless",false,"enable shared wireless maintenance in existing pass")
 flag.Parse()
 if flag.NArg()!=0||*authorize!="I_VERIFIED_AN_ISOLATED_PATHFINDER_RETENTION_CLONE"{return errors.New("explicit isolated retention authorization required")}
 data,e:=configBytes(*file);if e!=nil{return e}
 r,s,interval,timeout,e:=retention.ParseRuntime(data);if e!=nil{return e}
 if e=sensoringest.CheckVerificationRoot(r.ReadyDir);e!=nil{return e}
 if *wireless{if e=sensoringest.CheckWirelessCandidateRoot(r.ReadyDir);e!=nil{return e}}
 var wirelessState retention.WirelessMaintenanceState
 if (*sharedWireless||r.WirelessAdmission)&&*wireless{return errors.New("wireless maintenance profiles are mutually exclusive")}
 if *sharedWireless||r.WirelessAdmission{s.WirelessState=&wirelessState}
 // Build a local socket configuration explicitly. No network fallback,
 // service file, password, or database selection from the operator.
 cfg,e:=pgx.ParseConfig("host=/tmp port=5432 user=postgres dbname=pathfinder_c1_clone sslmode=disable connect_timeout=5");if e!=nil{return e}
 cfg.Host=r.Socket;cfg.User=r.Role;cfg.Database="pathfinder_c1_clone"
 cfg.Password="";cfg.TLSConfig=nil;cfg.Fallbacks=nil
 cfg.RuntimeParams=map[string]string{"application_name":"pathfinder-retention"}
 ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop()
 e=retention.RunPeriodic(ctx,interval,timeout,*once,func(work context.Context)error{
  conn,e:=pgx.ConnectConfig(work,cfg.Copy());if e!=nil{return e}
  defer func(){closeCtx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel();_ = conn.Close(closeCtx)}()
  if *wireless{
   report,e:=retention.RunWirelessCandidatePass(work,conn,r.ReadyDir,s,&wirelessState)
   b,x:=json.Marshal(report);if x!=nil{return x}
   fmt.Printf("PATHFINDER_WIRELESS_CANDIDATE_PASS utc=%s report=%s\n",time.Now().UTC().Format(time.RFC3339),b)
   return e
  }
  report,e:=retention.RunMaintenancePass(work,conn,r.ReadyDir,s)
  b,x:=json.Marshal(report);if x!=nil{return x}
  fmt.Printf("PATHFINDER_RETENTION_PASS utc=%s report=%s\n",time.Now().UTC().Format(time.RFC3339),b)
  return e
 },func(e error){if e!=nil{fmt.Fprintf(os.Stderr,"PATHFINDER_RETENTION_BLOCKED err=%v\n",e)}})
 if errors.Is(e,context.Canceled)&&ctx.Err()!=nil{return nil}
 return e
}
func main(){if e:=run();e!=nil{fmt.Fprintln(os.Stderr,e);os.Exit(1)}}
