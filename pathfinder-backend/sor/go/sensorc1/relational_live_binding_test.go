package sensorc1

import(
 "os"
 "path/filepath"
 "testing"
)

func TestRetainedProjectionTuningPreservesBinding(t *testing.T){
 path:=filepath.Join(t.TempDir(),".binding")
 original:=retainedLiveBinding{Epoch:"pathfinder-retained-live-v1",Side:"a",DB:"pathfinder_c1_clone",OID:"123",Role:"pf_retained_a",Socket:"/tmp",Options:relationalDispatchOptions{ReadyRoot:"/ready",BRoot:"/b",CRoot:"/c",Contract:"contract",MaxRecords:4096,MaxBytes:8<<20,WirelessRecords:1024},Roster:[]LiveSensor{{SensorID:"sensor",SensorUUID:"00000000-0000-0000-0000-000000000001"}}}
 if e:=checkRetainedLiveBinding(path,original);e!=nil{t.Fatal(e)}
 before,e:=os.ReadFile(path);if e!=nil{t.Fatal(e)}
 tuned:=original;tuned.Options.MaxRecords=16384;tuned.Options.MaxBytes=32<<20
 if e=checkRetainedLiveBinding(path,tuned);e!=nil{t.Fatal("performance-only change rejected",e)}
 after,e:=os.ReadFile(path);if e!=nil||string(after)!=string(before){t.Fatal("original binding changed",e)}
 for _,change:=range []func(*retainedLiveBinding){
  func(b *retainedLiveBinding){b.OID="456"},
  func(b *retainedLiveBinding){b.Options.ReadyRoot="/other"},
  func(b *retainedLiveBinding){b.Options.Contract="other"},
  func(b *retainedLiveBinding){b.Options.WirelessRecords=2048},
  func(b *retainedLiveBinding){b.Role="pf_retained_c"},
 }{
  bad:=tuned;change(&bad)
  if e=checkRetainedLiveBinding(path,bad);e==nil{t.Fatal("immutable binding changed")}
 }
}
func TestRetainedStageSQLTuning(t *testing.T){
 if got:=retainedStageSQLTuning("b");got["cursor_tuple_fraction"]!="1.0"||got["work_mem"]!="32MB"{t.Fatal(got)}
 if got:=retainedStageSQLTuning("c");got["plan_cache_mode"]!="force_custom_plan"||got["work_mem"]!="64MB"{t.Fatal(got)}
 for _,side:=range []string{"a","reclaim","maintenance"}{if len(retainedStageSQLTuning(side))!=0{t.Fatal(side)}}
}
