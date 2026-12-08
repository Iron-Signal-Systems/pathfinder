//go:build linux || freebsd || darwin

package sender

import (
 "bytes"
 "errors"
 "path/filepath"
 "testing"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
)
func wirelessReleaseRaw[T w.Facts](t *testing.T,r w.Record[T])[]byte{t.Helper();x,e:=w.Encode(r);if e!=nil{t.Fatal(e)};return append(x,'\n')}
func TestWirelessReleaseCandidate(t *testing.T){
 root:=t.TempDir()
 x:=w.WiFiRecord{SchemaVersion:1,SensorID:"fixture",CaptureInstance:"epoch",InterfaceName:"wlan0",CaptureMethod:"passive_frame",TimestampSource:"driver_clock",Kind:"beacon",DecodeState:"complete",WindowSeconds:300,FirstNS:1,LastNS:2,Count:3000}
 raw:=wirelessReleaseRaw(t,x)
 c,e:=OpenWirelessReleaseCandidate(filepath.Join(root,"wifi"),"fixture","wifi",1<<20,nil);if e!=nil{t.Fatal(e)}
 r,e:=c.Publish("original",raw);if e!=nil{t.Fatal(e)}
 c,e=OpenWirelessReleaseCandidate(filepath.Join(root,"wifi"),"fixture","wifi",1<<20,nil);if e!=nil{t.Fatal(e)}
 got,body,e:=c.ReadOriginal("original");if e!=nil||got!=r||!bytes.Equal(body,raw){t.Fatal(got,e)}
 if got,e=c.Publish("original",raw);e!=nil||got!=r{t.Fatal(got,e)}
 x.Count++;if _,e=c.Publish("original",wirelessReleaseRaw(t,x));!errors.Is(e,ErrConflict){t.Fatal("changed original accepted",e)}
 if _,e=c.Publish("bad",append([]byte{' '},raw...));e==nil{t.Fatal("noncanonical accepted")}
 if _,e=OpenWirelessReleaseCandidate(filepath.Join(root,"wifi"),"fixture","bluetooth_le",1<<20,nil);!errors.Is(e,ErrConflict){t.Fatal("lane rebound",e)}
 if _,e=OpenReleaseSpool(filepath.Join(root,"live"),"fixture","wifi","1",1<<20);e==nil{t.Fatal("ordinary live lane enabled")}
 if _,_,e=Seal("fixture","wifi","1","original",raw);e==nil{t.Fatal("legacy delivery enabled")}
 for _,stream:=range []string{"bluetooth_classic","bluetooth_le"}{
  lane,e:=OpenWirelessReleaseCandidate(filepath.Join(root,stream),"fixture",stream,1<<20,nil);if e!=nil{t.Fatal(e)}
  if _,e=lane.Publish("wrong",raw);e==nil{t.Fatal("cross-stream record accepted")}
 }
}
