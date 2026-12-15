//go:build linux && (amd64 || arm64)

package radioproducer
import (
 "context"
 "testing"
 "time"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/radio/bluetooth"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/wirelesscapture"
)
type testHCISession struct{closed chan struct{}}
func(s testHCISession)Close(context.Context)error{close(s.closed);return nil}
func TestCanonicalHCIStartsMonitorBeforeDiscoveryAndPublishesSeparateLanes(t *testing.T){
 ctx,cancel:=context.WithTimeout(context.Background(),3*time.Second);defer cancel()
 ready:=make(chan struct{});opened:=make(chan struct{});closed:=make(chan struct{})
 c:=CanonicalHCIConfig{Scope:wirelesscapture.Scope{Sensor:"pi-zero2",Instance:"test",Interface:"hci0",WindowSeconds:300},Discovery:bluetooth.Schedule{LEWindow:time.Hour,OperationTimeout:time.Second},Limits:w.Limits{MaxEntries:16,MaxKeyBytes:32768},FlushInterval:time.Second}
 open:=func(_ context.Context,_ bluetooth.Mode)(bluetooth.Session,error){
  select{case <-ready:default:t.Error("discovery started before monitor")}
  close(opened);return testHCISession{closed},nil
 }
 a:=leFixture(1)
 classic:=w.ClassicRecord{SchemaVersion:1,SensorID:"pi-zero2",CaptureInstance:"test",InterfaceName:"hci0",CaptureMethod:"passive_report",TimestampSource:"host_receive",Kind:"extended_inquiry_result",DecodeState:"complete",WindowSeconds:300,FirstNS:1,LastNS:1,Count:1}
 monitor:=func(child context.Context,_ uint16,_ wirelesscapture.Scope,signal func(),emit func(wirelesscapture.Reports)error,_ func()error)(wirelesscapture.MonitorStats,error){
  close(ready);signal()
  select{case <-opened:case <-child.Done():return wirelesscapture.MonitorStats{},child.Err()}
  e:=emit(wirelesscapture.Reports{LE:[]w.LERecord{a,a},Classic:[]w.ClassicRecord{classic}})
  cancel();return wirelesscapture.MonitorStats{LE:2,Classic:1},e
 }
 var ls,cs uint64;var stats CanonicalHCIReport
 e:=runCanonicalHCI(ctx,c,open,func(r w.LERecord)error{ls+=uint64(r.Count);return nil},func(r w.ClassicRecord)error{cs+=uint64(r.Count);return nil},func(r CanonicalHCIReport)error{stats=r;return nil},monitor)
 if e!=nil||ls!=2||cs!=1||stats.LE.SubmittedRecords!=1||stats.Classic.SubmittedRecords!=1||stats.LE.PendingReports!=0||stats.Classic.PendingReports!=0{t.Fatal(e,ls,cs,stats)}
 select{case <-closed:default:t.Fatal("owned discovery session not released")}
}
