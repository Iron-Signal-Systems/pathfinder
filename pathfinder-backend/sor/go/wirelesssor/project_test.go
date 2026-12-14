package wirelesssor
import (
 "testing"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
)
func ptr[T any](v T)*T{return &v}
const sensor="00000000-0000-0000-0000-000000000001"
const batch="00000000-0000-0000-0000-000000000002"
func wifi()w.WiFiRecord{return w.WiFiRecord{SchemaVersion:1,SensorID:"wireless-test",CaptureInstance:"epoch",InterfaceName:"wlan0",CaptureMethod:"passive_frame",TimestampSource:"driver_clock",Kind:"beacon",DecodeState:"complete",WindowSeconds:300,FirstNS:1,LastNS:2,Count:3000,Facts:w.WiFiFacts{SSIDHex:ptr(""),PairwiseCiphers:[]string{"000fac04","000fac04"}}}}
func appendRecord[T w.Facts](t *testing.T,a *Window[T],n int64,r w.Record[T]){t.Helper();raw,e:=w.Encode(r);if e!=nil{t.Fatal(e)};if e=a.Append(n,raw);e!=nil{t.Fatal(e)}}
func TestProjectionExact(t *testing.T){
 a,e:=NewWindow[w.WiFiFacts](sensor,batch,"wireless-test",1);if e!=nil{t.Fatal(e)}
 r:=wifi();appendRecord(t,a,1,r);r.FirstNS=2;r.LastNS=3;appendRecord(t,a,2,r)
 if a.Len()!=2||a.DistinctFacts()!=1{t.Fatal("repeated tuple duplicated")}
 r.Facts.SSIDHex=nil;appendRecord(t,a,3,r)
 r.Facts.PairwiseCiphers=[]string{};appendRecord(t,a,4,r)
 r.Facts.PairwiseCiphers=nil;appendRecord(t,a,5,r)
 if a.DistinctFacts()!=4{t.Fatal("null empty collapsed")}
 for _,v:=range a.facts{if len(v.scalar)!=len(families["wifi"].fields){t.Fatal("roster width")}}
 if e:=a.Append(7,[]byte("{}"));e==nil{t.Fatal("ordinal gap")}
 if a.Len()!=5{t.Fatal("changed after rejection")}
}
func TestAllRosters(t *testing.T){
 for _,tc:=range []struct{stream string;fact projectedFact}{
 {"wifi",must(project(w.WiFiFacts{}))},{"bluetooth_classic",must(project(w.ClassicFacts{}))},{"bluetooth_le",must(project(w.LEFacts{}))},
 }{if len(tc.fact.scalar)!=len(families[tc.stream].fields){t.Fatal(tc.stream)}}
}
func must(f projectedFact,e error)projectedFact{if e!=nil{panic(e)};return f}
