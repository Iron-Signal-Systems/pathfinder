package hostsample

import("context";"errors";"strings";"testing";"time")
func fixtureConfig()Config{return Config{Pool:"work",Parent:"work/pathfinder/optic",Jail:"pathfinder-optic",ParentQuota:1000,StagingQuota:200,ArtifactQuota:300,DatabaseQuota:400,MemoryBytes:1000,PoolReserve:100,HostCPUPercent:25,RequireRacct:true,Timeout:time.Second,MaxCPUInterval:time.Minute}}
func TestHostSample(t *testing.T){
 c:=fixtureConfig();ticks:=0;run:=func(_ context.Context,path string,args ...string)(string,error){
 switch path{
 case "/sbin/sysctl":if args[1]=="kern.cp_time"{ticks++;if ticks==1{return "10 0 10 0 80",nil};return "30 0 30 0 140",nil};return "0\n1\n32\n200\n100\n300\n",nil
 case "/usr/bin/rctl":if strings.Join(args," ")!="-u jail:pathfinder-optic"{t.Fatal(args)};return "pcpu=400\nmemoryuse=600\ncputime=12\n",nil
 case "/sbin/zfs":return "work\t3000\t2000\tnone\nwork/pathfinder/optic\t400\t600\t1000\nwork/pathfinder/optic/staging\t20\t180\t200\nwork/pathfinder/optic/artifacts\t100\t200\t300\nwork/pathfinder/optic/database\t100\t300\t400\n",nil
 };return "",errors.New("unexpected command")
 }
 s,e:=newSampler(c,run);if e!=nil{t.Fatal(e)}
 if _,e=s.Read(context.Background(),true);e==nil{t.Fatal("first CPU observation accepted")}
 v,e:=s.Read(context.Background(),true);if e!=nil{t.Fatal(e)}
 if !v.JailAccounting||v.JailCPU!=50||v.HostCPU!=40||v.JailMemory!=60||v.HostMemoryPressure!=50||v.Pressure.CPUPercent!=50||v.Pressure.MemoryPercent!=60||v.Pressure.StoragePercent!=40||v.Storage.PoolFree!=2000{t.Fatal(v)}
}
func TestInvalidMeasurements(t *testing.T){
 for _,s:=range []string{"pcpu=2","pcpu=1 pcpu=2 memoryuse=4","pcpu=1 memoryuse=-1","pcpu=1 memoryuse=2K"}{if _,_,e:=parseRacct(s);e==nil{t.Fatal("accepted RACCT",s)}}
 for _,s:=range []string{"1 2 3 4","1 2 -3 4 5","1 2 3 4 5 6"}{if _,e:=parseCPU(s);e==nil{t.Fatal("accepted CPU",s)}}
 if _,e:=cpuDelta([5]uint64{1},[5]uint64{});e==nil{t.Fatal("accepted reset")}
 if _,e:=cpuDelta([5]uint64{},[5]uint64{});e==nil{t.Fatal("accepted zero interval")}
 for _,s:=range []string{"work\t1\t2\tnone\nwork\t1\t2\tnone","unexpected\t1\t2\t3","work\t1K\t2\tnone"}{if _,e:=parseZFS(s,[]string{"work"});e==nil{t.Fatal("accepted ZFS",s)}}
}
func TestUnavailableHost(t *testing.T){
 for _,sysctl:=range []string{"1 1 32 200 100 300","0 0 32 200 100 300","0 1 32 200 300 100"}{
  s,e:=newSampler(fixtureConfig(),func(context.Context,string,...string)(string,error){return sysctl,nil});if e!=nil{t.Fatal(e)};if _,e=s.Read(context.Background(),true);e==nil{t.Fatal("accepted invalid host")}
 }
 c:=fixtureConfig();c.Parent="other/path";if _,e:=newSampler(c,func(context.Context,string,...string)(string,error){return "",nil});e==nil{t.Fatal("accepted unrelated pool")}
}
func TestOutputBound(t *testing.T){var b limitedBuffer;if _,e:=b.Write(make([]byte,maxOutput));e!=nil{t.Fatal(e)};if _,e:=b.Write([]byte("x"));e==nil{t.Fatal("output exceeds bound")}}

func TestAdaptiveWithoutRacct(t *testing.T){
 c:=fixtureConfig();c.RequireRacct=false
 for _,status:=range []string{"0","1"}{
  ticks:=0
  run:=func(_ context.Context,path string,args ...string)(string,error){
   switch path{
   case "/sbin/sysctl":
    if args[1]=="kern.cp_time"{ticks++;if ticks==1{return "10 0 10 0 80",nil};return "30 0 30 0 140",nil}
    return "0\n"+status+"\n32\n200\n100\n300\n",nil
   case "/usr/bin/rctl":t.Fatal("adaptive mode invoked rctl")
   case "/sbin/zfs":return "work\t3000\t2000\tnone\nwork/pathfinder/optic\t400\t600\t1000\nwork/pathfinder/optic/staging\t20\t180\t200\nwork/pathfinder/optic/artifacts\t100\t200\t300\nwork/pathfinder/optic/database\t100\t300\t400\n",nil
   };return "",errors.New("unexpected command")
  }
  s,e:=newSampler(c,run);if e!=nil{t.Fatal(e)}
  if _,e=s.Read(context.Background(),true);e==nil{t.Fatal("first CPU observation accepted")}
  v,e:=s.Read(context.Background(),true);if e!=nil||v.JailAccounting||v.JailCPU!=0||v.JailMemory!=0||v.Pressure.CPUPercent!=40||v.Pressure.MemoryPercent!=50||v.Pressure.StoragePercent!=40{t.Fatal(v,e)}
 }
}
func TestCommaDelimitedRacct(t *testing.T){
 cpu,mem,e:=parseRacct("pcpu=400,memoryuse=600,cputime=12\n");if e!=nil||cpu!=400||mem!=600{t.Fatal(cpu,mem,e)}
}
