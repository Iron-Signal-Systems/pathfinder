//go:build linux && (amd64 || arm64)

package main

import (
 "context"
 "encoding/json"
 "flag"
 "fmt"
 "net"
 "os"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/radio/wifi"
)

func run()error{
 name:=flag.String("interface","","wireless interface to inspect")
 seconds:=flag.Int("seconds",15,"per-operation timeout")
 passive:=flag.Bool("passive-scan",false,"explicitly request passive scan before cache dump")
 flag.Parse()
 if *name==""||*seconds<1||*seconds>60||flag.NArg()!=0{return fmt.Errorf("invalid diagnostic configuration")}
 iface,err:=net.InterfaceByName(*name)
 if err!=nil{return err}
 if *passive{
  scanCtx,scanCancel:=context.WithTimeout(context.Background(),time.Duration(*seconds)*time.Second)
  scan,err:=wifi.PassiveScan(scanCtx,uint32(iface.Index))
  scanCancel()
  result,_:=json.Marshal(scan)
  fmt.Printf("PATHFINDER_WIFI_SCAN_PROBE_STATS %s\n",result)
  if err!=nil{return err}
 }
 ctx,cancel:=context.WithTimeout(context.Background(),time.Duration(*seconds)*time.Second)
 defer cancel()
 var signal,age,boot,ies,malformed uint64
 s,err:=wifi.ReadCache(ctx,uint32(iface.Index),func(b wifi.BSS)error{
  if b.SignalMBM!=nil||b.SignalUnspecified!=nil{signal++}
  if b.SeenMSAgo!=nil{age++}
  if b.LastSeenBootNS!=nil{boot++}
  if b.InformationElements!=nil||b.BeaconElements!=nil{ies++}
  if b.InformationElements!=nil&&b.InformationElements.State!="complete"||b.BeaconElements!=nil&&b.BeaconElements.State!="complete"{malformed++}
  return nil
 })
 result,_:=json.Marshal(map[string]interface{}{"dump":s,"signal_entries":signal,"age_entries":age,"boot_time_entries":boot,"ie_entries":ies,"malformed_ie_entries":malformed,"scan_requested":*passive,"cache_entries_are_independent_sightings":false})
 fmt.Printf("PATHFINDER_WIFI_CACHE_PROBE_STATS %s\n",result)
 return err
}
func main(){if err:=run();err!=nil{fmt.Fprintln(os.Stderr,err);os.Exit(1)}}
