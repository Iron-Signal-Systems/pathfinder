//go:build linux || freebsd || darwin
package sender
import(
 "bytes"
 "context"
 "net/http"
 "path/filepath"
 "testing"
 "time"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
)
func canonicalWiFi()w.WiFiRecord{return w.WiFiRecord{SchemaVersion:1,SensorID:"pi-zero2",CaptureInstance:"epoch",InterfaceName:"wlan0",CaptureMethod:"passive_frame",TimestampSource:"host_receive",Kind:"beacon",DecodeState:"complete",WindowSeconds:300,FirstNS:1,LastNS:2,Count:2}}
func canonicalClassic()w.ClassicRecord{return w.ClassicRecord{SchemaVersion:1,SensorID:"pi-zero2",CaptureInstance:"epoch",InterfaceName:"hci0",CaptureMethod:"passive_report",TimestampSource:"host_receive",Kind:"extended_inquiry_result",DecodeState:"complete",WindowSeconds:300,FirstNS:1,LastNS:2,Count:2}}
func canonicalLE()w.LERecord{return w.LERecord{SchemaVersion:1,SensorID:"pi-zero2",CaptureInstance:"epoch",InterfaceName:"hci0",CaptureMethod:"passive_report",TimestampSource:"host_receive",Kind:"advertisement",DecodeState:"complete",WindowSeconds:300,FirstNS:1,LastNS:2,Count:2}}
func TestWirelessLocalCustody(t *testing.T){
 root,err:=filepath.EvalSymlinks(t.TempDir());if err!=nil{t.Fatal(err)}
 for _,stream:=range []string{"wifi","bluetooth_classic","bluetooth_le"}{
  t.Run(stream,func(t *testing.T){
   spool,e:=OpenReleaseSpool(filepath.Join(root,"release",stream),"pi-zero2",stream,"1",8<<20);if e!=nil{t.Fatal(e)}
   cfg:=ActiveConfig{Root:filepath.Join(root,"active",stream),MaxBytes:1<<20,MaxRecords:2,RolloverInterval:time.Minute,SyncInterval:time.Second,ManagedReceipts:true,LinkReleases:true,RecordTimeOnly:true}
   writer,e:=OpenActiveWriter(cfg,spool);if e!=nil{t.Fatal(e)}
   store,e:=NewProducerStore(writer);if e!=nil{t.Fatal(e)}
   if _,e=store.Write([]byte("{}\n"));e==nil{t.Fatal("arbitrary JSON accepted")}
   var raw []byte
   switch stream{
   case "wifi":raw,e=w.Encode(canonicalWiFi());if store.WriteCanonicalLE(canonicalLE())==nil{t.Fatal("cross lane")};if e==nil{e=store.WriteCanonicalWiFi(canonicalWiFi())}
   case "bluetooth_classic":raw,e=w.Encode(canonicalClassic());if store.WriteCanonicalWiFi(canonicalWiFi())==nil{t.Fatal("cross lane")};if e==nil{e=store.WriteCanonicalClassic(canonicalClassic())}
   case "bluetooth_le":raw,e=w.Encode(canonicalLE());if store.WriteCanonicalClassic(canonicalClassic())==nil{t.Fatal("cross lane")};if e==nil{e=store.WriteCanonicalLE(canonicalLE())}
   }
   if e!=nil{t.Fatal(e)}
   if e=store.Close();e!=nil{t.Fatal(e)}
   keys,_,e:=spool.keysAndUsed();if e!=nil||len(keys)!=1{t.Fatal(keys,e)}
   release,body,e:=spool.load(keys[0]);if e!=nil||release.Stream!=stream||release.RecordCount!=1||!bytes.Equal(body,append(raw,'\n')){t.Fatal(release,e)}
   if _,e=spool.Publish("invalid",[]byte("{}\n"));e==nil{t.Fatal("invalid direct publication accepted")}
   if _,_,e=Seal("pi-zero2",stream,"1","batch",body);e==nil{t.Fatal("legacy transport enabled")}
   c:=&Client{http:&http.Client{}};if _,e=c.Deliver(context.Background(),release.descriptor(),body);e==nil{t.Fatal("legacy network delivery enabled")}
   writer,e=OpenActiveWriter(cfg,spool);if e!=nil{t.Fatal(e)};if e=writer.Close();e!=nil{t.Fatal(e)}
  })
 }
}
