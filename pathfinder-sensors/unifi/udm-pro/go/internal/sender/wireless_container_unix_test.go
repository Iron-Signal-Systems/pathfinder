//go:build linux || freebsd || darwin

package sender

import (
 "bytes"
 "context"
 "errors"
 "io"
 "path/filepath"
 "testing"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
)
func TestWirelessSharedContainerCandidate(t *testing.T){
 root:=t.TempDir();ctx:=context.Background()
 wifi:=w.WiFiRecord{SchemaVersion:1,SensorID:"fixture",CaptureInstance:"epoch",InterfaceName:"wlan0",CaptureMethod:"passive_frame",TimestampSource:"driver_clock",Kind:"beacon",DecodeState:"complete",WindowSeconds:300,FirstNS:1,LastNS:2,Count:3000}
 classic:=w.ClassicRecord{SchemaVersion:1,SensorID:"fixture",CaptureInstance:"epoch",InterfaceName:"hci0",CaptureMethod:"active_discovery",TimestampSource:"api_report",Kind:"inquiry_result",DecodeState:"complete",WindowSeconds:300,FirstNS:3,LastNS:4,Count:5}
 le:=w.LERecord{SchemaVersion:1,SensorID:"fixture",CaptureInstance:"epoch",InterfaceName:"hci0",CaptureMethod:"passive_report",TimestampSource:"api_report",Kind:"advertisement",DecodeState:"complete",WindowSeconds:300,FirstNS:5,LastNS:6,Count:7}
 raws:=map[string][]byte{"wifi":wirelessReleaseRaw(t,wifi),"bluetooth_classic":wirelessReleaseRaw(t,classic),"bluetooth_le":wirelessReleaseRaw(t,le)}
 lanes:=map[string]*WirelessReleaseCandidate{}
 for stream,raw:=range raws{
  l,e:=OpenWirelessReleaseCandidate(filepath.Join(root,stream),"fixture",stream,1<<20,nil);if e!=nil{t.Fatal(e)}
  if _,e=l.Publish("same-id",raw);e!=nil{t.Fatal(e)};lanes[stream]=l
 }
 poolRoot:=filepath.Join(root,"pool")
 p,e:=OpenWirelessContainerCandidate(poolRoot,"fixture",64<<20,1<<20,nil);if e!=nil{t.Fatal(e)}
 for _,stream:=range []string{"wifi","bluetooth_classic","bluetooth_le"}{
  n,e:=p.Handoff(ctx,lanes[stream],8);if e!=nil||n!=1{t.Fatal(stream,n,e)}
 }
 got,e:=p.Pending();if e!=nil||len(got)!=3{t.Fatal(len(got),e)}
 for _,c:=range got{
  reader,e:=c.Open();if e!=nil{t.Fatal(e)}
  plan,e:=bulk.ReadManifest(reader,bulk.MaxWireBytes);if e!=nil{reader.Close();t.Fatal(e)}
  e=bulk.ReadMemberStreams(reader,plan,func(d bulk.Descriptor,r io.Reader)error{
   var raw bytes.Buffer;if e:=bulk.DecodeMemberTo(d,r,&raw);e!=nil{return e}
   if !bytes.Equal(raw.Bytes(),raws[d.Stream]){return ErrConflict}
   return nil
  });reader.Close();if e!=nil{t.Fatal(e)}
  d:=plan.Manifest.Members[0]
  // Even an exactly shaped receipt cannot authorize wireless settlement.
  resp:=bulk.Response{Status:"preserved",ManifestSHA256:plan.ID,Receipts:[]bulk.Receipt{{SensorID:d.SensorID,Stream:d.Stream,BatchID:d.BatchID,SHA256:d.PayloadSHA256,RecordCount:d.RecordCount}}}
  if e=p.pool.Settle(c,resp);!errors.Is(e,ErrReceipt){t.Fatal("wireless settlement enabled",e)}
 }
 if e=p.Close();e!=nil{t.Fatal(e)}
 if ordinary,e:=OpenVersionedContainerPool(poolRoot,64<<20,1<<20,nil,"fixture",CandidateObservationVersion);e==nil{ordinary.Close();t.Fatal("normal pool adopted wireless custody")}
 p,e=OpenWirelessContainerCandidate(poolRoot,"fixture",64<<20,1<<20,nil);if e!=nil{t.Fatal(e)};defer p.Close()
 // Simulate an interrupted producer-to-pool handoff: original still
 // exists after durable pool publication. Exact replay retires it once.
 if _,e=lanes["wifi"].Publish("same-id",raws["wifi"]);e!=nil{t.Fatal(e)}
 if n,e:=p.Handoff(ctx,lanes["wifi"],8);e!=nil||n!=1{t.Fatal(n,e)}
 got,e=p.Pending();if e!=nil||len(got)!=3{t.Fatal("replay duplicated custody",len(got),e)}
 wifi.Count++
 if _,e=lanes["wifi"].Publish("same-id",wirelessReleaseRaw(t,wifi));e!=nil{t.Fatal(e)}
 if _,e=p.Handoff(ctx,lanes["wifi"],8);!errors.Is(e,ErrConflict){t.Fatal("conflicting replay accepted",e)}
 if _,_,e=lanes["wifi"].ReadOriginal("same-id");e!=nil{t.Fatal("conflict lost producer original",e)}
}
