package main
import(
 "context"
 "flag"
 "fmt"
 "os"
 "os/signal"
 "strings"
 "syscall"
 "time"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorc1"
)
func main(){
 var o sensorc1.LiveOptions
 flag.StringVar(&o.Directory,"ready-dir","","receiver-owned read-only READY directory")
 flag.StringVar(&o.StateDir,"state-dir","","private side-specific checkpoint directory")
 flag.StringVar(&o.Socket,"socket","","local PostgreSQL Unix socket directory")
 flag.StringVar(&o.Role,"role","","dedicated database role")
 flag.StringVar(&o.Side,"side","","a (writer) or b (verifier)")
 flag.StringVar(&o.Authorization,"authorization","","explicit isolated clone authorization")
 flag.StringVar(&o.Sensor.SensorID,"sensor-id","","registered sensor key")
 flag.StringVar(&o.Sensor.SensorUUID,"sensor-uuid","","registered sensor UUID")
 flag.IntVar(&o.Workers,"workers",0,"legacy fixed worker count 1-16 (exclusive with adaptive bounds)")
 flag.IntVar(&o.MinWorkers,"min-workers",0,"minimum adaptive workers, default 1")
 flag.IntVar(&o.MaxWorkers,"max-workers",0,"maximum adaptive workers, default 16")
 flag.DurationVar(&o.PollInterval,"poll",5*time.Second,"reconciliation interval")
 flag.BoolVar(&o.Relational,"relational-only",false,"require fresh relational-only SoR catalog")
 flag.StringVar(&o.VerificationRoot,"verified-dir","","B-only proof publication directory; empty disables retirement")
 flag.BoolVar(&o.ExpirationDisposition,"expiration-disposition",false,"B-only disposition of independently verified wholly expired originals")
 flag.BoolVar(&o.WirelessAdmission,"development-wireless",false,"explicit isolated wireless relational admission")
 flag.BoolVar(&o.WirelessVerifiedRetirement,"wireless-verified-retirement",false,"B only: exact wireless proof publication; no age expiry")
 flag.BoolVar(&o.V7Admission,"development-v7",false,"explicit V7 relational admission after schema and retention acceptance")
 flag.BoolVar(&o.MixedAdmission,"mixed-retention-admission",false,"enable bounded mixed-age relational admission and independent verification")
 flag.Func("sensor", "registered sensor key=UUID (repeat for shared roster; exclusive with legacy flags)",func(s string)error{
  key,uuid,ok:=strings.Cut(s,"=");if !ok||key==""||uuid==""{return fmt.Errorf("sensor must be key=UUID")}
  o.Sensors=append(o.Sensors,sensorc1.LiveSensor{SensorID:key,SensorUUID:uuid});return nil
 })
 flag.Parse()
 fixed,adaptive:=false,false
 flag.Visit(func(f *flag.Flag){switch f.Name{case "workers":fixed=true;case "min-workers","max-workers":adaptive=true}})
 if !fixed{
  if o.MinWorkers==0{o.MinWorkers=1}
  if o.MaxWorkers==0{o.MaxWorkers=16}
 }
 if fixed&&(adaptive||o.Workers<1){fmt.Fprintln(os.Stderr,"invalid fixed/adaptive worker configuration");os.Exit(2)}
 if flag.NArg()!=0{fmt.Fprintln(os.Stderr,"unexpected positional arguments");os.Exit(2)}
 o.Report=func(p sensorc1.LiveProgress){fmt.Printf("PATHFINDER_LIVE side=%s completed=%d records=%d deferred=%d retention_blocked=%d control_pending=%d expired_batches=%d expired_records=%d mixed_batches=%d mixed_retained_records=%d mixed_expired_records=%d\n",p.Side,p.Completed,p.Records,p.Deferred,p.RetentionBlocked,p.ControlPending,p.ExpiredBatches,p.ExpiredRecords,p.MixedBatches,p.MixedRetainedRecords,p.MixedExpiredRecords)}
 ctx,cancel:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer cancel()
 if err:=sensorc1.RunLive(ctx,o);err!=nil{fmt.Fprintln(os.Stderr,"PATHFINDER_LIVE_FAILED:",err);os.Exit(1)}
}
