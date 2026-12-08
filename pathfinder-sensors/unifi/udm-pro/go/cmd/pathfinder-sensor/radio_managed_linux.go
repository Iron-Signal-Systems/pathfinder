//go:build linux && (amd64 || arm64)

package main

import(
 "context"
 "encoding/json"
 "fmt"
 "io"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/radio/bluetooth"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/radio/bluez"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/radio/radioproducer"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/radio/wifi"
)
func launchRadioProducers(c managedConfig,lanes map[string]managedLane,d io.Writer,launch func(string,func(context.Context)error)){
 if w:=c.WiFi;w!=nil{
  launch("wifi",func(ctx context.Context)error{
   id,err:=radioproducer.LinuxIdentity(c.SensorID);if err!=nil{return err}
   schedule:=wifi.Schedule{Interval:seconds(w.IntervalSeconds),OperationTimeout:seconds(w.OperationTimeoutSeconds),Passive:w.PassiveScan}
   return radioproducer.RunWiFi(ctx,id,w.Interface,schedule,lanes["wifi"].store,func(r radioproducer.WiFiCycleReport)error{
    b,err:=json.Marshal(r);if err!=nil{return err}
    _,err=fmt.Fprintf(d,"PATHFINDER_WIFI_ACQUISITION %s\n",b);return err
   })
  })
 }
 if b:=c.Bluetooth;b!=nil{
  launch("bluetooth",func(ctx context.Context)error{
   id,err:=radioproducer.LinuxIdentity(c.SensorID);if err!=nil{return err}
   schedule:=bluetooth.Schedule{LEWindow:seconds(b.LESec),ClassicWindow:seconds(b.ClassicSec),IdleWindow:seconds(b.IdleSec),OperationTimeout:seconds(b.OperationTimeoutSeconds)}
   return radioproducer.RunBluetooth(ctx,id,b.Controller,schedule,bluez.Open(b.BusSocket,b.Controller),lanes["bluetooth"].store,func(r radioproducer.BluetoothReport)error{
    raw,err:=json.Marshal(r);if err!=nil{return err}
    _,err=fmt.Fprintf(d,"PATHFINDER_BLUETOOTH_ACQUISITION_FINAL %s\n",raw);return err
   })
  })
 }
}
// Keep new radio telemetry out of the admitted health/2 wire schema
// until receiver validation and relational projection are implemented.
func reportRadioHealth(c managedConfig,lanes map[string]managedLane,d io.Writer){
 for _,stream:=range []string{"wifi","bluetooth"}{
  lane,ok:=lanes[stream];if !ok{continue}
  stats:=lane.writer.Stats()
  pressure:=lane.store.PressureStats()
  fmt.Fprintf(d,"PATHFINDER_RADIO_CUSTODY stream=%s written=%d released=%d pressure_retries=%d pressure_expired=%d\n",stream,stats.Written,stats.Released,pressure.Retries,pressure.Expired)
 }
}
