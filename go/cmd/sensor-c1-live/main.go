package main
import(
 "context"
 "flag"
 "fmt"
 "os"
 "os/signal"
 "syscall"
 "time"
 "github.com/Iron-Signal-Systems/pathfinder/go/internal/sensorc1"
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
 flag.IntVar(&o.Workers,"workers",2,"bounded worker count 1-16")
 flag.DurationVar(&o.PollInterval,"poll",5*time.Second,"reconciliation interval")
 flag.Parse()
 if flag.NArg()!=0{fmt.Fprintln(os.Stderr,"unexpected positional arguments");os.Exit(2)}
 o.Report=func(p sensorc1.LiveProgress){fmt.Printf("PATHFINDER_LIVE side=%s completed=%d records=%d deferred=%d\n",p.Side,p.Completed,p.Records,p.Deferred)}
 ctx,cancel:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer cancel()
 if err:=sensorc1.RunLive(ctx,o);err!=nil{fmt.Fprintln(os.Stderr,"PATHFINDER_LIVE_FAILED:",err);os.Exit(1)}
}
