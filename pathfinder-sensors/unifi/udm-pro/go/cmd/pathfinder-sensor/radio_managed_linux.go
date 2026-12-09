//go:build linux && (amd64 || arm64)
package main
import(
 "context"
 "crypto/rand"
 "encoding/hex"
 "encoding/json"
 "fmt"
 "io"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/radio/bluetooth"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/radio/wifi"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/radio/bluez"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/radio/radioproducer"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/wirelesscapture"
)
func launchRadioProducers(c managedConfig,lanes map[string]managedLane,d io.Writer,launch func([]string,func(context.Context)error)){
 if x:=c.WiFi;x!=nil{
  launch([]string{"wifi"},func(ctx context.Context)error{
   id,e:=radioproducer.LinuxIdentity(c.SensorID);if e!=nil{return e}
   var epoch [16]byte;if _,e=rand.Read(epoch[:]);e!=nil{return e}
   cfg:=radioproducer.CanonicalWiFiConfig{Scope:wirelesscapture.Scope{Sensor:id.SensorID,Instance:id.BootID+"-"+hex.EncodeToString(epoch[:]),Interface:x.Interface,WindowSeconds:x.WindowSeconds},Schedule:wifi.Schedule{Interval:seconds(x.IntervalSeconds),OperationTimeout:seconds(x.OperationTimeoutSeconds),Passive:x.PassiveScan},Limits:w.Limits{MaxEntries:x.SummaryMaxEntries,MaxKeyBytes:x.SummaryMaxKeyBytes},FlushInterval:seconds(x.SummaryFlushSeconds)}
   return radioproducer.RunCanonicalWiFi(ctx,cfg,lanes["wifi"].store.WriteCanonicalWiFi,func(r radioproducer.CanonicalWiFiReport)error{
    raw,e:=json.Marshal(r);if e!=nil{return e}
    _,e=fmt.Fprintf(d,"PATHFINDER_CANONICAL_WIFI_CYCLE %s\n",raw);return e
   })
  })
 }
 if b:=c.Bluetooth;b!=nil{
  launch([]string{"bluetooth_classic","bluetooth_le"},func(ctx context.Context)error{
   id,e:=radioproducer.LinuxIdentity(c.SensorID);if e!=nil{return e}
   var epoch [16]byte;if _,e=rand.Read(epoch[:]);e!=nil{return e}
   radio:=fmt.Sprintf("hci%d",b.Controller)
   cfg:=radioproducer.CanonicalHCIConfig{Controller:b.Controller,Scope:wirelesscapture.Scope{Sensor:id.SensorID,Instance:id.BootID+"-"+hex.EncodeToString(epoch[:]),Interface:radio,Radio:&radio,WindowSeconds:b.WindowSeconds},Discovery:bluetooth.Schedule{LEWindow:seconds(b.LESec),ClassicWindow:seconds(b.ClassicSec),IdleWindow:seconds(b.IdleSec),OperationTimeout:seconds(b.OperationTimeoutSeconds)},Limits:w.Limits{MaxEntries:b.SummaryMaxEntries,MaxKeyBytes:b.SummaryMaxKeyBytes},FlushInterval:seconds(b.SummaryFlushSeconds)}
   return radioproducer.RunCanonicalHCI(ctx,cfg,bluez.Open(b.BusSocket,b.Controller),lanes["bluetooth_le"].store.WriteCanonicalLE,lanes["bluetooth_classic"].store.WriteCanonicalClassic,func(r radioproducer.CanonicalHCIReport)error{
    raw,e:=json.Marshal(r);if e!=nil{return e}
    _,e=fmt.Fprintf(d,"PATHFINDER_CANONICAL_HCI_FINAL %s\n",raw);return e
   })
  })
 }
}
func reportRadioHealth(c managedConfig,lanes map[string]managedLane,d io.Writer){
 for _,stream:=range []string{"wifi","bluetooth_classic","bluetooth_le"}{
  lane,ok:=lanes[stream];if !ok{continue}
  stats:=lane.writer.Stats();pressure:=lane.store.PressureStats()
  fmt.Fprintf(d,"PATHFINDER_RADIO_CUSTODY stream=%s written=%d released=%d pressure_retries=%d pressure_expired=%d\n",stream,stats.Written,stats.Released,pressure.Retries,pressure.Expired)
 }
}
