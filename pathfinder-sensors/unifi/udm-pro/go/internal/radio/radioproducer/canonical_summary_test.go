package radioproducer

import (
 "errors"
 "testing"
 "time"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
)
func leFixture(at int64)w.LERecord{
 return w.LERecord{SchemaVersion:1,SensorID:"pi-zero2",CaptureInstance:"test",InterfaceName:"hci0",CaptureMethod:"passive_report",TimestampSource:"host_receive",Kind:"advertisement",DecodeState:"complete",WindowStartNS:at-at%300000000000,WindowSeconds:300,FirstNS:at,LastNS:at,Count:1}
}
func TestCanonicalSummaryExactWindowAndIdleFlush(t *testing.T){
 var got []w.LERecord
 l,e:=newSummaryLane(w.Limits{MaxEntries:2,MaxKeyBytes:8192},time.Second,func(r w.LERecord)error{
  raw,e:=w.Encode(r);if e!=nil{return e}
  decoded,e:=w.Decode[w.LEFacts](raw,"pi-zero2");if e!=nil{return e}
  got=append(got,decoded);return nil
 });if e!=nil{t.Fatal(e)}
 now:=time.Now()
 a,b:=leFixture(1),leFixture(2)
 a.RSSI=&w.Measurement{Count:1,MinimumDBM:-60,MaximumDBM:-60,SumDBM:-60}
 b.RSSI=&w.Measurement{Count:1,MinimumDBM:-40,MaximumDBM:-40,SumDBM:-40}
 for _,r:=range []w.LERecord{a,b,leFixture(300000000001)}{if e=l.add(now,r);e!=nil{t.Fatal(e)}}
 if len(got)!=1||got[0].Count!=2||got[0].FirstNS!=1||got[0].LastNS!=2||got[0].RSSI.SumDBM!=-100||got[0].RSSI.MinimumDBM!=-60||got[0].RSSI.MaximumDBM!=-40{t.Fatal(got)}
 if e=l.tick(now.Add(time.Second));e!=nil{t.Fatal(e)}
 if len(got)!=2||l.stats().PendingReports!=0||l.stats().SubmittedReports!=3{t.Fatal(got,l.stats())}
}
func TestCanonicalSummaryPressureAndSinkFailure(t *testing.T){
 var got []w.LERecord
 sentinel:=errors.New("custody unavailable")
 fail:=false
 l,e:=newSummaryLane(w.Limits{MaxEntries:1,MaxKeyBytes:8192},time.Second,func(r w.LERecord)error{if fail{return sentinel};got=append(got,r);return nil});if e!=nil{t.Fatal(e)}
 now:=time.Now();a,b:=leFixture(1),leFixture(2);b.Kind="scan_response"
 if e=l.add(now,a);e!=nil{t.Fatal(e)}
 fail=true
 if e=l.add(now,b);!errors.Is(e,sentinel){t.Fatal(e)}
 if s:=l.stats();s.AcceptedReports!=1||s.PendingReports!=1||s.SubmittedReports!=0{t.Fatal(s)}
 fail=false
 if e=l.add(now,b);e!=nil{t.Fatal(e)}
 if e=l.flush();e!=nil{t.Fatal(e)}
 if len(got)!=2||got[0].Kind!="advertisement"||got[1].Kind!="scan_response"||l.stats().PendingReports!=0{t.Fatal(got,l.stats())}
}
