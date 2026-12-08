//go:build linux && (arm64 || amd64)

package main

import (
 "context"
 "encoding/json"
 "flag"
 "fmt"
 "os"
 "os/signal"
 "path/filepath"
 "syscall"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/radio/bluetooth"
)

func run()error{
 duration:=flag.Int("seconds",90,"total diagnostic duration")
 le:=flag.Int("le-seconds",30,"LE discovery window; zero disables")
 classic:=flag.Int("classic-seconds",30,"Classic discovery window; zero disables")
 idle:=flag.Int("idle-seconds",0,"idle time between cycles")
 controller:=flag.Uint("controller",0,"controller index")
 socket:=flag.String("bus-socket","/run/dbus/system_bus_socket","local system D-Bus socket")
 flag.Parse()
 if *duration<1||*duration>600||*controller>=65535||*le<0||*le>600||*classic<0||*classic>600||*idle<0||*idle>600||!filepath.IsAbs(*socket)||flag.NArg()!=0{return fmt.Errorf("invalid diagnostic configuration")}
 schedule:=bluetooth.Schedule{LEWindow:time.Duration(*le)*time.Second,ClassicWindow:time.Duration(*classic)*time.Second,IdleWindow:time.Duration(*idle)*time.Second,OperationTimeout:10*time.Second}
 if err:=schedule.Validate();err!=nil{return err}
 parent,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM)
 defer stop()
 ctx,cancel:=context.WithTimeout(parent,time.Duration(*duration)*time.Second)
 defer cancel()
 ready:=make(chan struct{})
 type result struct{stats bluetooth.Stats;le,classic,unknown uint64;err error}
 received:=make(chan result,1)
 go func(){
  var r result
  r.stats,r.err=bluetooth.ListenReady(ctx,uint16(*controller),func(){close(ready)},func(d bluetooth.Discovery)error{
   switch d.Transport{case "le":r.le++;case "bredr":r.classic++;default:r.unknown++}
   return nil
  })
  received<-r
 }()
 select{
 case r:=<-received:return fmt.Errorf("listener exited before readiness: %v",r.err)
 case <-ctx.Done():<-received;return ctx.Err()
 case <-ready:
 }
 fmt.Println("PATHFINDER_BLUETOOTH_SESSION_PROBE_READY")
 scheduleDone:=make(chan error,1)
 go func(){scheduleDone<-schedule.Run(ctx,sessionProvider(connectBlueZ(*socket,uint16(*controller))))}()
 var r result
 var sessionErr error
 select{
 case r=<-received:cancel();sessionErr=<-scheduleDone
 case sessionErr=<-scheduleDone:cancel();r=<-received
 }
 b,_:=json.Marshal(map[string]interface{}{"socket":r.stats,"le":r.le,"classic":r.classic,"unknown":r.unknown})
 fmt.Printf("PATHFINDER_BLUETOOTH_SESSION_PROBE_STATS %s\n",b)
 if r.err!=nil{return r.err}
 return sessionErr
}
func main(){if err:=run();err!=nil{fmt.Fprintln(os.Stderr,err);os.Exit(1)}}
