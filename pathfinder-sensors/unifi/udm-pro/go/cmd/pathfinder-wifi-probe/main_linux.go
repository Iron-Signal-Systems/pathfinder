//go:build linux && (amd64 || arm64)

package main

import (
 "context"
 "encoding/json"
 "flag"
 "fmt"
 "net"
 "os"
 "os/signal"
 "syscall"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/radio/wifi"
)

func run()error{
 name:=flag.String("interface","","wireless interface to inspect")
 seconds:=flag.Int("seconds",15,"per-operation timeout")
 passive:=flag.Bool("passive-scan",false,"explicitly request passive scan before cache dump")
 cycles:=flag.Uint64("cycles",1,"bounded number of acquisition cycles")
 interval:=flag.Int("interval-seconds",60,"delay between completed cycles")
 flag.Parse()
 if *name==""||*seconds<1||*seconds>60||*cycles<1||*cycles>60||*interval<1||*interval>3600||flag.NArg()!=0{return fmt.Errorf("invalid diagnostic configuration")}
 ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop()
 s:=wifi.Schedule{Interval:time.Duration(*interval)*time.Second,OperationTimeout:time.Duration(*seconds)*time.Second,Passive:*passive,MaxCycles:*cycles}
 var completed,failed uint64
 err:=s.Run(ctx,func()(uint32,error){
  iface,err:=net.InterfaceByName(*name);if err!=nil{return 0,err};return uint32(iface.Index),nil
 },wifi.PassiveScan,wifi.ReadCache,func(c wifi.Cycle)error{
  b,e:=json.Marshal(c);if e!=nil{return e}
  if _,e=fmt.Printf("PATHFINDER_WIFI_CYCLE %s\n",b);e!=nil{return e}
  completed++
  if c.ScanError!=""||c.DumpError!=""||!c.Dump.Complete{failed++}
  return nil
 })
 fmt.Printf("PATHFINDER_WIFI_SUMMARY cycles=%d failed=%d cancelled=%t\n",completed,failed,ctx.Err()!=nil)
 if err!=nil{return err}
 if failed!=0||completed!=*cycles{return fmt.Errorf("Wi-Fi diagnostic incomplete or failed")}
 return nil
}
func main(){if err:=run();err!=nil{fmt.Fprintln(os.Stderr,err);os.Exit(1)}}
