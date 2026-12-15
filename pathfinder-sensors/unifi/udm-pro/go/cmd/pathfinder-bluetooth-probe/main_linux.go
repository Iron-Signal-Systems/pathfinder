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

type counts struct {
 LE uint64 `json:"le"`
 Classic uint64 `json:"classic"`
 Unknown uint64 `json:"unknown"`
 RSSIAvailable uint64 `json:"rssi_available"`
 WithManufacturerData uint64 `json:"with_manufacturer_data"`
 WithElements uint64 `json:"with_elements"`
 MalformedElements uint64 `json:"malformed_elements"`
}

func main(){
 seconds:=flag.Int("seconds",90,"bounded diagnostic listening duration")
 controller:=flag.Uint("controller",0,"Linux HCI controller index")
 flag.Parse()
 if *seconds<1||*seconds>600||*controller>=65535||flag.NArg()!=0{fmt.Fprintln(os.Stderr,"invalid diagnostic arguments");os.Exit(2)}
 ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM)
 defer stop()
 ctx,cancel:=context.WithTimeout(ctx,time.Duration(*seconds)*time.Second)
 defer cancel()
 var c counts
 stats,err:=bluetooth.ListenReady(ctx,uint16(*controller),func(){fmt.Println("PATHFINDER_BLUETOOTH_PROBE_READY")},func(d bluetooth.Discovery)error{
  switch d.Transport{case "le":c.LE++;case "bredr":c.Classic++;default:c.Unknown++}
  if d.RSSIDBm!=nil{c.RSSIAvailable++}
  if len(d.Elements)>0{c.WithElements++}
  if d.ElementState!="complete"{c.MalformedElements++}
  for _,el:=range d.Elements{if el.Type==0xff{c.WithManufacturerData++;break}}
  return nil
 })
 b,_:=json.Marshal(struct{Socket bluetooth.Stats `json:"socket"`;Discovery counts `json:"discovery"`}{stats,c})
 fmt.Printf("PATHFINDER_BLUETOOTH_PROBE_STATS %s\n",b)
 if err!=nil{fmt.Fprintln(os.Stderr,err);os.Exit(1)}
}
