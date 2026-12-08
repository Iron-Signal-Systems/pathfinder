//go:build linux && (arm64 || amd64)

package main

import (
 "context"
 "encoding/json"
 "flag"
 "fmt"
 "os"
 "os/signal"
 "syscall"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/radio/bluetooth"
)

func main(){
 seconds:=flag.Int("seconds",90,"bounded diagnostic listening duration")
 controller:=flag.Uint("controller",0,"Linux HCI controller index")
 flag.Parse()
 if *seconds<1||*seconds>600||*controller>=65535||flag.NArg()!=0{fmt.Fprintln(os.Stderr,"invalid diagnostic arguments");os.Exit(2)}
 ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM)
 defer stop()
 ctx,cancel:=context.WithTimeout(ctx,time.Duration(*seconds)*time.Second)
 defer cancel()
 enc:=json.NewEncoder(os.Stdout)
 stats,err:=bluetooth.Listen(ctx,uint16(*controller),func(d bluetooth.Discovery)error{return enc.Encode(d)})
 b,_:=json.Marshal(stats)
 fmt.Fprintf(os.Stderr,"PATHFINDER_BLUETOOTH_PROBE_STATS %s\n",b)
 if err!=nil{fmt.Fprintln(os.Stderr,err);os.Exit(1)}
}
