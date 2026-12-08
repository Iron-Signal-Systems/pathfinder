//go:build linux || freebsd || darwin

package sender

import(
 "bytes"
 "context"
 "net/http"
 "path/filepath"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wireless"
)
func TestWirelessLocalCustody(t *testing.T){
 root,err:=filepath.EvalSymlinks(t.TempDir());if err!=nil{t.Fatal(err)}
 at:=time.Date(2026,12,8,12,0,0,0,time.UTC)
 wifi:=wireless.WiFiRecord{SchemaVersion:"1",RecordType:"wifi_bss_cache",SensorID:"pi-zero2",BootID:"boot-1",AcquisitionID:"cycle-1",Interface:"wlan0",Evidence:wireless.WiFiBSS{InterfaceIndex:2,ReadAt:at,Source:"nl80211_bss_cache",BSSID:"02:00:00:00:00:01",RawBSSHex:"0a0001000200000000010000"}}
 bt:=wireless.BluetoothRecord{SchemaVersion:"1",RecordType:"bluetooth_discovery",SensorID:"pi-zero2",BootID:"boot-1",AcquisitionID:"event-1",Evidence:wireless.BluetoothDiscovery{Controller:0,ObservedAt:at,TimestampSource:"userspace_receive",Source:"linux_mgmt_device_found",Address:"02:00:00:00:00:02",AddressType:2,Transport:"le",RSSIRaw:127,Elements:[]wireless.BluetoothElement{},ElementState:"complete"}}
 for _,stream:=range []string{"wifi","bluetooth"}{
  t.Run(stream,func(t *testing.T){
   spool,err:=OpenReleaseSpool(filepath.Join(root,"release",stream),"pi-zero2",stream,"1",8<<20);if err!=nil{t.Fatal(err)}
   cfg:=ActiveConfig{Root:filepath.Join(root,"active",stream),MaxBytes:1<<20,MaxRecords:2,RolloverInterval:time.Minute,SyncInterval:time.Second}
   w,err:=OpenActiveWriter(cfg,spool);if err!=nil{t.Fatal(err)}
   store,err:=NewProducerStore(w);if err!=nil{t.Fatal(err)}
   if _,err=store.Write([]byte("{}\n"));err==nil{t.Fatal("arbitrary JSON accepted")}
   var line []byte
   if stream=="wifi"{
    if _,err=store.WriteBluetooth(bt,nil);err==nil{t.Fatal("wrong lane accepted")}
    line,err=store.WriteWiFi(wifi,nil)
   }else{
    if _,err=store.WriteWiFi(wifi,nil);err==nil{t.Fatal("wrong lane accepted")}
    line,err=store.WriteBluetooth(bt,nil)
   }
   if err!=nil{t.Fatal(err)}
   if err=store.Close();err!=nil{t.Fatal(err)}
   keys,_,err:=spool.keysAndUsed();if err!=nil||len(keys)!=1{t.Fatal(keys,err)}
   r,raw,err:=spool.load(keys[0]);if err!=nil||r.Stream!=stream||r.RecordCount!=1||!bytes.Equal(raw,line){t.Fatal(r,err)}
   if _,err=spool.Publish("invalid",[]byte("{}\n"));err==nil{t.Fatal("invalid direct publication accepted")}
   if _,_,err=Seal("pi-zero2",stream,"1","batch",raw);err==nil{t.Fatal("wireless transport sealing enabled prematurely")}
   c:=&Client{http:&http.Client{}}
   if _,err=c.Deliver(context.Background(),r.descriptor(),raw);err==nil{t.Fatal("wireless network delivery enabled prematurely")}
   // Existing lane can reopen without deleting or altering prior release.
   w,err=OpenActiveWriter(cfg,spool);if err!=nil{t.Fatal(err)}
   if err=w.Close();err!=nil{t.Fatal(err)}
   keys,_,err=spool.keysAndUsed();if err!=nil||len(keys)!=1{t.Fatal(keys,err)}
  })
 }
}
