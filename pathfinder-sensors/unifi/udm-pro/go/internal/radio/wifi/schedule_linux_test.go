//go:build linux && (amd64 || arm64)

package wifi

import(
 "context"
 "errors"
 "testing"
 "time"
)

func TestScheduleFailureAndRecovery(t *testing.T){
 s:=Schedule{Interval:60*time.Second,OperationTimeout:time.Second,Passive:true,MaxCycles:3}
 calls,scans,dumps,waits:=0,0,0,0
 var results []Cycle
 err:=s.run(context.Background(),func()(uint32,error){
  calls++;if calls==1{return 0,errors.New("missing interface")};return uint32(calls),nil
 },func(ctx context.Context,index uint32)(ScanResult,error){
  scans++;if _,ok:=ctx.Deadline();!ok{t.Fatal("missing timeout")}
  if index==2{return ScanResult{},errors.New("busy")};return ScanResult{Accepted:true,Notification:"results"},nil
 },func(ctx context.Context,index uint32,emit func(BSS)error)(DumpStats,error){
  dumps++;if _,ok:=ctx.Deadline();!ok{t.Fatal("missing timeout")}
  for _,age:=range []*uint32{nil,ptrAge(1),ptrAge(60001)}{
   if err:=emit(BSS{InterfaceIndex:index,SeenMSAgo:age});err!=nil{return DumpStats{},err}
  }
  if index==2{return DumpStats{Entries:3},errors.New("interrupted dump")}
  return DumpStats{Entries:3,Complete:true},nil
 },func(c Cycle)error{results=append(results,c);return nil},func(_ context.Context,d time.Duration)error{
  waits++;if d!=s.Interval{t.Fatal(d)};return nil
 })
 if err!=nil||calls!=3||scans!=2||dumps!=2||waits!=2||len(results)!=3{t.Fatalf("%v %d %d %d %d",err,calls,scans,dumps,waits)}
 if results[0].DumpError==""||results[1].ScanError==""||results[1].DumpError==""||results[1].Dump.Complete||!results[2].Dump.Complete||results[2].AgeAtMostInterval!=1||results[2].AgeAboveInterval!=1||results[2].AgeUnknown!=1{t.Fatalf("%+v",results)}
}
func ptrAge(v uint32)*uint32{return &v}

func TestScheduleReadOnlyAndSinkFailure(t *testing.T){
 s:=Schedule{Interval:time.Second,OperationTimeout:time.Second}
 marker:=errors.New("sink failure")
 err:=s.run(context.Background(),func()(uint32,error){return 2,nil},nil,func(context.Context,uint32,func(BSS)error)(DumpStats,error){return DumpStats{Complete:true},nil},func(c Cycle)error{
  if c.Scan!=nil||!c.Dump.Complete{t.Fatal(c)}
  return marker
 },func(context.Context,time.Duration)error{t.Fatal("wait after failure");return nil})
 if !errors.Is(err,marker){t.Fatal(err)}
}
func TestScheduleCancellation(t *testing.T){
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 s:=Schedule{Interval:time.Second,OperationTimeout:time.Second,Passive:true}
 reported:=false
 err:=s.run(ctx,func()(uint32,error){return 2,nil},func(context.Context,uint32)(ScanResult,error){cancel();return ScanResult{},ctx.Err()},func(context.Context,uint32,func(BSS)error)(DumpStats,error){t.Fatal("cache after cancellation");return DumpStats{},nil},func(c Cycle)error{reported=true;if c.ScanError==""||c.DumpError==""{t.Fatal(c)};return nil},waitInterval)
 if err!=nil||!reported{t.Fatalf("%v %t",err,reported)}
}
