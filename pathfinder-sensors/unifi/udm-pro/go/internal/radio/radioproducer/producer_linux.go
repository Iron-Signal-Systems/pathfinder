//go:build linux && (amd64 || arm64)

// Package radioproducer connects independent radio acquisition workers to
// typed durable producer sinks. It does not own transport or custody.
package radioproducer

import(
 "context"
 "crypto/rand"
 "encoding/hex"
 "errors"
 "fmt"
 "net"
 "os"
 "strings"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wireless"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/radio/bluetooth"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/radio/wifi"
)

type Identity struct{SensorID,BootID string}
func LinuxIdentity(sensor string)(Identity,error){
 raw,err:=os.ReadFile("/proc/sys/kernel/random/boot_id");if err!=nil{return Identity{},err}
 boot:=strings.TrimSpace(string(raw))
 if len(boot)!=36{return Identity{},errors.New("invalid kernel boot identity")}
 return Identity{SensorID:sensor,BootID:boot},nil
}
type acquisitionIDs struct{prefix string;sequence uint64}
func newIDs()(acquisitionIDs,error){
 var b [16]byte
 if _,err:=rand.Read(b[:]);err!=nil{return acquisitionIDs{},err}
 return acquisitionIDs{prefix:hex.EncodeToString(b[:])},nil
}
func(i *acquisitionIDs)next()string{i.sequence++;return fmt.Sprintf("%s-%d",i.prefix,i.sequence)}

type WiFiSink interface{
 WriteWiFi(wireless.WiFiRecord,[]byte)([]byte,error)
}
type BluetoothSink interface{
 WriteBluetooth(wireless.BluetoothRecord,[]byte)([]byte,error)
}
type WiFiCycleReport struct{
 AcquisitionID string
 Cycle wifi.Cycle
 Preserved uint64
}

// RunWiFi has one scheduler and one scratch buffer per interface. All
// entries from a cache acquisition share a cycle ID, even on partial dumps.
func RunWiFi(ctx context.Context,id Identity,name string,s wifi.Schedule,sink WiFiSink,report func(WiFiCycleReport)error)error{
 return runWiFi(ctx,id,name,s,sink,report,func()(uint32,error){
  link,err:=net.InterfaceByName(name);if err!=nil{return 0,err}
  return uint32(link.Index),nil
 },wifi.PassiveScan,wifi.ReadCache)
}
func runWiFi(ctx context.Context,id Identity,name string,s wifi.Schedule,sink WiFiSink,report func(WiFiCycleReport)error,resolve wifi.InterfaceFunc,scan wifi.ScanFunc,cache wifi.CacheFunc)error{
 if sink==nil||report==nil||resolve==nil||cache==nil{return errors.New("missing Wi-Fi producer dependency")}
 ids,err:=newIDs();if err!=nil{return err}
 var scratch []byte
 var cycleID string
 var preserved uint64
 var sinkErr error
 return s.Run(ctx,func()(uint32,error){
  cycleID=ids.next();preserved=0;sinkErr=nil
  return resolve()
 },scan,func(op context.Context,index uint32,emit func(wifi.BSS)error)(wifi.DumpStats,error){
  return cache(op,index,func(b wifi.BSS)error{
   if sinkErr!=nil{return sinkErr}
   if err:=emit(b);err!=nil{return err}
   r:=wireless.WiFiRecord{SchemaVersion:wireless.Version,RecordType:"wifi_bss_cache",SensorID:id.SensorID,BootID:id.BootID,AcquisitionID:cycleID,Interface:name,Evidence:b}
   scratch,sinkErr=sink.WriteWiFi(r,scratch)
   if sinkErr==nil{preserved++}
   return sinkErr
  })
 },func(c wifi.Cycle)error{
  return errors.Join(sinkErr,report(WiFiCycleReport{AcquisitionID:cycleID,Cycle:c,Preserved:preserved}))
 })
}

type BluetoothReport struct{
 Stats bluetooth.Stats
 Preserved uint64
}
type listenFunc func(context.Context,uint16,func(),func(bluetooth.Discovery)error)(bluetooth.Stats,error)

// RunBluetooth opens the management listener before starting discovery.
// The caller supplies the authorized BlueZ session provider. Failure in
// either component cancels the peer and releases its discovery session.
func RunBluetooth(ctx context.Context,id Identity,controller uint16,s bluetooth.Schedule,open bluetooth.OpenSession,sink BluetoothSink,report func(BluetoothReport)error)error{
 return runBluetooth(ctx,id,controller,s,open,sink,report,bluetooth.ListenReady)
}
func runBluetooth(ctx context.Context,id Identity,controller uint16,s bluetooth.Schedule,open bluetooth.OpenSession,sink BluetoothSink,report func(BluetoothReport)error,listen listenFunc)error{
 if sink==nil||report==nil||open==nil||listen==nil{return errors.New("missing Bluetooth producer dependency")}
 if err:=s.Validate();err!=nil{return err}
 ids,err:=newIDs();if err!=nil{return err}
 child,cancel:=context.WithCancel(ctx);defer cancel()
 ready:=make(chan struct{})
 type result struct{stats bluetooth.Stats;preserved uint64;err error}
 receiver:=make(chan result,1)
 go func(){
  var r result
  var scratch []byte
  r.stats,r.err=listen(child,controller,func(){close(ready)},func(d bluetooth.Discovery)error{
   record:=wireless.BluetoothRecord{SchemaVersion:wireless.Version,RecordType:"bluetooth_discovery",SensorID:id.SensorID,BootID:id.BootID,AcquisitionID:ids.next(),Evidence:d}
   var e error
   scratch,e=sink.WriteBluetooth(record,scratch)
   if e==nil{r.preserved++}
   return e
  })
  receiver<-r
 }()
 finish:=func(r result,other error)error{
  return errors.Join(r.err,other,report(BluetoothReport{Stats:r.stats,Preserved:r.preserved}))
 }
 select{
 case r:=<-receiver:
  if ctx.Err()==nil&&r.err==nil{r.err=errors.New("Bluetooth listener exited before ready")}
  return finish(r,nil)
 case <-ctx.Done():cancel();return finish(<-receiver,nil)
 case <-ready:
 }
 schedule:=make(chan error,1)
 go func(){schedule<-s.Run(child,open)}()
 select{
 case r:=<-receiver:
  if ctx.Err()==nil&&r.err==nil{r.err=errors.New("Bluetooth listener exited unexpectedly")}
  cancel();return finish(r,<-schedule)
 case e:=<-schedule:
  if ctx.Err()==nil&&e==nil{e=errors.New("Bluetooth schedule exited unexpectedly")}
  cancel();return finish(<-receiver,e)
 }
}

