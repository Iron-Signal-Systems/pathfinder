package main

import(
 "context"
 "errors"
 "io"
 "path/filepath"
 "flag"
 "fmt"
 "os"
 "os/signal"
 "strings"
 "syscall"
 "time"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorc1"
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

func main(){
 var o sensorc1.RetainedStageOptions
 file:=flag.String("config","","absolute root-controlled stage JSON; exclusive with operational flags")
 l:=&o.Live
 l.Relational=true;l.V7Admission=true;l.WirelessAdmission=true
 flag.StringVar(&l.Side,"side","","a, b, c or reclaim")
 flag.StringVar(&l.Directory,"ready-dir","","receiver-owned READY directory")
 flag.StringVar(&l.StateDir,"state-dir","","private stage state directory")
 flag.StringVar(&l.Socket,"socket","","local PostgreSQL Unix socket directory")
 flag.StringVar(&l.Role,"role","","dedicated pf_retained_* role")
 flag.StringVar(&l.Authorization,"authorization","","isolated clone authorization")
 flag.StringVar(&o.BRoot,"b-proof-dir","","independent B proof directory")
 flag.StringVar(&o.CRoot,"c-completion-dir","","independent C completion directory")
 flag.StringVar(&o.Contract,"contract-sha256","","pinned retained contract")
 flag.IntVar(&l.MinWorkers,"min-workers",1,"minimum workers")
 flag.IntVar(&l.MaxWorkers,"max-workers",4,"maximum workers")
 flag.DurationVar(&l.PollInterval,"poll",5*time.Second,"poll interval")
 flag.IntVar(&o.MaxRecords,"projection-records",4096,"wired projection records per window")
 flag.IntVar(&o.MaxBytes,"projection-bytes",8<<20,"wired projection source bytes per window")
 flag.IntVar(&o.WirelessRecords,"wireless-records",1024,"wireless records per window")
 flag.IntVar(&o.ReclaimLimit,"reclaim-limit",128,"pending originals examined per pass")
 flag.DurationVar(&o.ReclaimTimeout,"reclaim-timeout",45*time.Second,"reclaim pass timeout")
 flag.Func("sensor","registered key=UUID (repeat)",func(s string)error{
  key,id,ok:=strings.Cut(s,"=");if !ok||key==""||id==""{return fmt.Errorf("sensor must be key=UUID")}
  l.Sensors=append(l.Sensors,sensorc1.LiveSensor{SensorID:key,SensorUUID:id});return nil
 })
 flag.Parse()
 if *file!=""{
  allowed:=true
  flag.Visit(func(f *flag.Flag){if f.Name!="config"&&f.Name!="side"&&f.Name!="authorization"{allowed=false}})
  if !allowed{fmt.Fprintln(os.Stderr,"config cannot be combined with operational flags");os.Exit(2)}
  raw,e:=configBytes(*file);if e!=nil{fmt.Fprintln(os.Stderr,e);os.Exit(2)}
  o,e=sensorc1.ParseRetainedStageConfig(raw,l.Side,l.Authorization);if e!=nil{fmt.Fprintln(os.Stderr,e);os.Exit(2)}
 }
 if flag.NArg()!=0||len(l.Sensors)==0{fmt.Fprintln(os.Stderr,"explicit sensor roster required; no positional arguments");os.Exit(2)}
 l.Report=func(p sensorc1.LiveProgress){fmt.Printf("PATHFINDER_RETAINED side=%s completed=%d records=%d deferred=%d retention_blocked=%d\n",p.Side,p.Completed,p.Records,p.Deferred,p.RetentionBlocked)}
 o.ReportReclaim=func(a,b,c,d,e int64){fmt.Printf("PATHFINDER_RETAINED_RECLAIM examined=%d deferred=%d completed=%d records=%d replayed=%d\n",a,b,c,d,e)}
 ctx,cancel:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer cancel()
 if e:=sensorc1.RunRetainedStage(ctx,o);e!=nil{fmt.Fprintln(os.Stderr,"PATHFINDER_RETAINED_FAILED:",e);os.Exit(1)}
}
