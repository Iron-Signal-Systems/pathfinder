//go:build linux && (amd64 || arm64)

package radioproducer

import(
 "context"
 "errors"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wireless"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/radio/wifi"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/radio/bluetooth"
)
type wifiSink func(wireless.WiFiRecord,[]byte)([]byte,error)
func(f wifiSink)WriteWiFi(r wireless.WiFiRecord,b []byte)([]byte,error){return f(r,b)}
type btSink func(wireless.BluetoothRecord,[]byte)([]byte,error)
func(f btSink)WriteBluetooth(r wireless.BluetoothRecord,b []byte)([]byte,error){return f(r,b)}
func TestWiFiCycleIdentityAndSinkFailure(t *testing.T){
 for _,fail:=range []bool{false,true}{
  marker:=errors.New("custody full")
  var records []wireless.WiFiRecord
  var report WiFiCycleReport
  s:=wifi.Schedule{Interval:time.Second,OperationTimeout:time.Second,MaxCycles:1}
  err:=runWiFi(context.Background(),Identity{"pi-zero2","boot-1"},"wlan0",s,wifiSink(func(r wireless.WiFiRecord,b []byte)([]byte,error){
   records=append(records,r);if fail&&len(records)==2{return b,marker};return b,nil
  }),func(r WiFiCycleReport)error{report=r;return nil},func()(uint32,error){return 2,nil},nil,func(_ context.Context,index uint32,emit func(wifi.BSS)error)(wifi.DumpStats,error){
   for i:=0;i<2;i++{if e:=emit(wifi.BSS{InterfaceIndex:index});e!=nil{return wifi.DumpStats{},e}}
   return wifi.DumpStats{Complete:true},nil
  })
  if fail!=errors.Is(err,marker){t.Fatalf("sink failure %t: %v",fail,err)}
  if len(records)!=2||records[0].AcquisitionID!=records[1].AcquisitionID||report.AcquisitionID!=records[0].AcquisitionID{t.Fatal("cycle identity changed")}
  want:=uint64(2);if fail{want=1};if report.Preserved!=want{t.Fatal(report)}
 }
}
type session struct{}
func(session)Close(context.Context)error{return nil}
func TestBluetoothReadyBeforeDiscoveryAndUniqueEvents(t *testing.T){
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 opened:=make(chan struct{})
 var records []wireless.BluetoothRecord
 var final BluetoothReport
 s:=bluetooth.Schedule{LEWindow:time.Hour,OperationTimeout:time.Second}
 err:=runBluetooth(ctx,Identity{"pi-zero2","boot-1"},0,s,func(context.Context,bluetooth.Mode)(bluetooth.Session,error){
  close(opened);return session{},nil
 },btSink(func(r wireless.BluetoothRecord,b []byte)([]byte,error){records=append(records,r);return b,nil}),func(r BluetoothReport)error{final=r;return nil},func(c context.Context,_ uint16,ready func(),emit func(bluetooth.Discovery)error)(bluetooth.Stats,error){
  select{case <-opened:t.Error("discovery before listener ready");default:}
  ready()
  select{case <-opened:case <-time.After(time.Second):return bluetooth.Stats{},errors.New("discovery not started")}
  for i:=0;i<2;i++{if e:=emit(bluetooth.Discovery{});e!=nil{return bluetooth.Stats{},e}}
  cancel();<-c.Done();return bluetooth.Stats{Delivered:2},nil
 })
 if err!=nil||len(records)!=2||records[0].AcquisitionID==records[1].AcquisitionID||final.Preserved!=2{t.Fatalf("%v %v %v",err,records,final)}
}
