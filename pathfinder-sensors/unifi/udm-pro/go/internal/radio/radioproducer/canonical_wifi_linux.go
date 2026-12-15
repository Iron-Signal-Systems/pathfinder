//go:build linux && (amd64 || arm64)
package radioproducer
import(
 "context"
 "errors"
 "net"
 "time"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/radio/wifi"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/wirelesscapture"
)
type CanonicalWiFiConfig struct{
 Scope wirelesscapture.Scope
 Schedule wifi.Schedule
 Limits w.Limits
 FlushInterval time.Duration
}
type CanonicalWiFiReport struct{
 Cycle wifi.Cycle
 Summary SummaryStats
 Rejected uint64
}
func RunCanonicalWiFi(ctx context.Context,c CanonicalWiFiConfig,publish func(w.WiFiRecord)error,report func(CanonicalWiFiReport)error)error{
 return runCanonicalWiFi(ctx,c,publish,report,func()(uint32,error){
  link,e:=net.InterfaceByName(c.Scope.Interface);if e!=nil{return 0,e};return uint32(link.Index),nil
 },wifi.PassiveScan,wifi.ReadCache)
}
func runCanonicalWiFi(ctx context.Context,c CanonicalWiFiConfig,publish func(w.WiFiRecord)error,report func(CanonicalWiFiReport)error,resolve wifi.InterfaceFunc,scan wifi.ScanFunc,cache wifi.CacheFunc)error{
 if ctx==nil||report==nil||cache==nil||c.Scope.Sensor==""||c.Scope.Instance==""||c.Scope.Interface==""||c.Scope.WindowSeconds<1||c.Scope.WindowSeconds>3600||3600%c.Scope.WindowSeconds!=0{return errors.New("invalid canonical Wi-Fi configuration")}
 lane,e:=newSummaryLane(c.Limits,c.FlushInterval,publish);if e!=nil{return e}
 var rejected uint64
 var sinkErr error
 e=c.Schedule.Run(ctx,resolve,scan,func(op context.Context,index uint32,emit func(wifi.BSS)error)(wifi.DumpStats,error){
  return cache(op,index,func(b wifi.BSS)error{
   if sinkErr!=nil{return sinkErr}
   if e:=emit(b);e!=nil{return e}
   record,e:=wirelesscapture.DecodeWiFiCache(c.Scope,b);if e!=nil{rejected++;return nil}
   if e=lane.add(time.Now(),record);e!=nil{rejected++;sinkErr=e;return e}
   return nil
  })
 },func(cycle wifi.Cycle)error{
  // Submit the bounded cache cycle before the next scan. Repeated exact
  // facts share the same UTC window and can be combined downstream.
  if sinkErr==nil{sinkErr=lane.flush()}
  return errors.Join(sinkErr,report(CanonicalWiFiReport{Cycle:cycle,Summary:lane.stats(),Rejected:rejected}))
 })
 if e!=nil{return e}
 return lane.flush()
}
