// Package hostsample measures resource pressure on the FreeBSD host, not
// inside the OPTIC jail. It has no authority to modify resource controls.
package hostsample

import (
 "bytes"
 "context"
 "errors"
 "fmt"
 "math"
 "os/exec"
 "regexp"
 "runtime"
 "strconv"
 "strings"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/budget"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/pressure"
)

type Config struct {
 Pool, Parent, Jail string
 ParentQuota, StagingQuota, ArtifactQuota, DatabaseQuota, MemoryBytes, PoolReserve int64
 HostCPUPercent int
 RequireRacct bool
 Timeout, MaxCPUInterval time.Duration
}
type Dataset struct { Used, Available, Quota int64 }
type Reading struct {
 Storage budget.Sample
 Pool, Parent, Staging, Artifacts, Database Dataset
 Pressure pressure.Sample
 JailCPU, HostCPU, JailMemory, HostMemoryPressure int
 JailAccounting bool
}
type command func(context.Context,string,...string)(string,error)
type Sampler struct {
 cfg Config
 run command
 last [5]uint64
 lastAt time.Time
 lastCPUCount int64
}
var identifier=regexp.MustCompile("^[A-Za-z][A-Za-z0-9_.-]{0,127}$")
var datasetName=regexp.MustCompile("^[A-Za-z][A-Za-z0-9_.-]{0,127}(/[A-Za-z0-9][A-Za-z0-9_.-]{0,127})+$")
const maxValue int64=1<<60
const maxOutput=64<<10

func New(c Config)(*Sampler,error){
 if runtime.GOOS!="freebsd"{return nil,errors.New("host sampling requires FreeBSD")}
 return newSampler(c,execute)
}
func newSampler(c Config,run command)(*Sampler,error){
 if run==nil||!identifier.MatchString(c.Pool)||!identifier.MatchString(c.Jail)||!datasetName.MatchString(c.Parent)||!strings.HasPrefix(c.Parent,c.Pool+"/")||len(c.Parent)>200||c.HostCPUPercent<1||c.HostCPUPercent>100||c.Timeout<=0||c.Timeout>30*time.Second||c.MaxCPUInterval<c.Timeout||c.MaxCPUInterval>10*time.Minute{return nil,errors.New("invalid host sampling configuration")}
 for _,v:=range []int64{c.ParentQuota,c.StagingQuota,c.ArtifactQuota,c.DatabaseQuota,c.MemoryBytes,c.PoolReserve}{if v<1||v>maxValue{return nil,errors.New("invalid host resource limit")}}
 if c.StagingQuota>c.ParentQuota||c.ArtifactQuota>c.ParentQuota-c.StagingQuota||c.DatabaseQuota>c.ParentQuota-c.StagingQuota-c.ArtifactQuota{return nil,errors.New("child quotas exceed parent")}
 return &Sampler{cfg:c,run:run},nil
}
type limitedBuffer struct{buf bytes.Buffer}
func(b *limitedBuffer)Write(p []byte)(int,error){if len(p)>maxOutput-b.buf.Len(){return 0,errors.New("host command output exceeds bound")};return b.buf.Write(p)}
func execute(ctx context.Context,path string,args ...string)(string,error){
 cmd:=exec.CommandContext(ctx,path,args...);cmd.Env=[]string{"LANG=C","LC_ALL=C","PATH=/sbin:/bin:/usr/sbin:/usr/bin"}
 var out limitedBuffer;cmd.Stdout=&out;cmd.WaitDelay=time.Second
 if err:=cmd.Run();err!=nil{return "",fmt.Errorf("host read failed: %w",err)}
 return out.buf.String(),nil
}
func number(s string)(int64,error){
 n,e:=strconv.ParseInt(s,10,64);if e!=nil||n<0||n>maxValue||strconv.FormatInt(n,10)!=s{return 0,errors.New("invalid host counter")};return n,nil
}
func pct(n,d int64)int{if n>=d{return 100};if n==0{return 0};return int(math.Ceil(100*float64(n)/float64(d)))}
func max(a,b int)int{if a>b{return a};return b}
func min64(a,b int64)int64{if a<b{return a};return b}
func parseCPU(s string)([5]uint64,error){
 var a [5]uint64;f:=strings.Fields(s);if len(f)!=5{return a,errors.New("invalid CPU counter shape")}
 for i,x:=range f{n,e:=number(x);if e!=nil{return a,e};a[i]=uint64(n)}
 return a,nil
}
func cpuDelta(old,next [5]uint64)(int,error){
 var busy,total uint64
 for i,v:=range next{if v<old[i]{return 0,errors.New("CPU counters reset")};d:=v-old[i];total+=d;if i!=4{busy+=d}}
 if total==0{return 0,errors.New("CPU interval has no ticks")}
 return int(math.Ceil(100*float64(busy)/float64(total))),nil
}
func parseRacct(s string)(int64,int64,error){
 seen:=map[string]int64{}
 for _,line:=range strings.FieldsFunc(s,func(r rune)bool{return r==','||r=='\n'||r=='\r'||r=='\t'||r==' '} ){k,v,ok:=strings.Cut(line,"=");if !ok||k==""{return 0,0,errors.New("invalid RACCT row")};if _,ok:=seen[k];ok{return 0,0,errors.New("duplicate RACCT resource")};n,e:=number(v);if e!=nil{return 0,0,e};seen[k]=n}
 cpu,ok:=seen["pcpu"];mem,ok2:=seen["memoryuse"];if !ok||!ok2{return 0,0,errors.New("required RACCT counters missing")};return cpu,mem,nil
}
func parseZFS(s string,want []string)(map[string]Dataset,error){
 m:=map[string]Dataset{};expected:=map[string]bool{};for _,x:=range want{expected[x]=true}
 for _,line:=range strings.Split(strings.TrimSpace(s),"\n"){
  f:=strings.Split(line,"\t");if len(f)!=4||!expected[f[0]]{return nil,errors.New("unexpected ZFS dataset")}
  if _,ok:=m[f[0]];ok{return nil,errors.New("duplicate ZFS dataset")}
  u,e:=number(f[1]);if e!=nil{return nil,e};a,e:=number(f[2]);if e!=nil{return nil,e}
  var q int64;if f[3]!="none"&&f[3]!="0"{q,e=number(f[3]);if e!=nil{return nil,e}}
  m[f[0]]=Dataset{u,a,q}
 }
 if len(m)!=len(want){return nil,errors.New("missing ZFS dataset")}
 return m,nil
}
// Read requires two CPU observations. A failed or stale sample is never
// usable; callers must pause new work. Only a single host coordinator may call
// Read. At is the oldest command start, not a freshened publication timestamp.
func(s *Sampler)Read(ctx context.Context,pending bool)(Reading,error){
 var out Reading;c:=s.cfg;at:=time.Now()
 ctx,cancel:=context.WithTimeout(ctx,c.Timeout);defer cancel()
 v,e:=s.run(ctx,"/sbin/sysctl","-n","security.jail.jailed","kern.racct.enable","hw.ncpu","vm.stats.vm.v_free_count","vm.stats.vm.v_free_min","vm.stats.vm.v_free_target");if e!=nil{return out,e}
 f:=strings.Fields(v);if len(f)!=6||f[0]!="0"||(f[1]!="0"&&f[1]!="1"){return out,errors.New("invalid host resource state")}
 if c.RequireRacct&&f[1]!="1"{return out,errors.New("required RACCT unavailable")}
 n,e:=number(f[2]);if e!=nil||n<1||n>65536{return out,errors.New("invalid host CPU count")}
 free,e:=number(f[3]);if e!=nil{return out,e};floor,e:=number(f[4]);if e!=nil{return out,e};target,e:=number(f[5]);if e!=nil||target<=floor||floor==0{return out,errors.New("invalid VM pressure thresholds")}
 v,e=s.run(ctx,"/sbin/sysctl","-n","kern.cp_time");if e!=nil{return out,e}
 ticks,e:=parseCPU(v);if e!=nil{return out,e}
 old,lastAt,oldCount:=s.last,s.lastAt,s.lastCPUCount;s.last,s.lastAt,s.lastCPUCount=ticks,at,n
 if lastAt.IsZero()||at.Sub(lastAt)>c.MaxCPUInterval||oldCount!=n{return out,errors.New("CPU baseline requires a fresh interval")}
 hostCPU,e:=cpuDelta(old,ticks);if e!=nil{return out,e}
 out.HostCPU=hostCPU
 if c.RequireRacct{
  v,e=s.run(ctx,"/usr/bin/rctl","-u","jail:"+c.Jail);if e!=nil{return out,e}
  cpu,mem,e:=parseRacct(v);if e!=nil{return out,e}
  // RACCT pcpu is percent of one logical CPU, not percent of the host.
  out.JailCPU=pct(cpu,n*int64(c.HostCPUPercent))
  out.JailMemory=pct(mem,c.MemoryBytes)
  out.JailAccounting=true
 }
 if free<=floor{out.HostMemoryPressure=100}else if free<target{out.HostMemoryPressure=pct(target-free,target-floor)}
 names:=[]string{c.Pool,c.Parent,c.Parent+"/staging",c.Parent+"/artifacts",c.Parent+"/database"}
 args:=append([]string{"list","-Hp","-t","filesystem","-o","name,used,available,quota"},names...)
 v,e=s.run(ctx,"/sbin/zfs",args...);if e!=nil{return Reading{},e};d,e:=parseZFS(v,names);if e!=nil{return Reading{},e}
 out.Pool,out.Parent,out.Staging,out.Artifacts,out.Database=d[names[0]],d[names[1]],d[names[2]],d[names[3]],d[names[4]]
 if out.Parent.Quota!=c.ParentQuota||out.Staging.Quota!=c.StagingQuota||out.Artifacts.Quota!=c.ArtifactQuota||out.Database.Quota!=c.DatabaseQuota{return Reading{},errors.New("configured ZFS quota mismatch")}
 if out.Staging.Used>out.Parent.Used||out.Artifacts.Used>out.Parent.Used-out.Staging.Used||out.Database.Used>out.Parent.Used-out.Staging.Used-out.Artifacts.Used{return Reading{},errors.New("inconsistent ZFS used accounting")}
 out.Storage=budget.Sample{At:at,ParentUsed:out.Parent.Used,StagingUsed:out.Staging.Used,ArtifactUsed:out.Artifacts.Used,PoolFree:out.Pool.Available}
 storage:=0
 for _,x:=range []Dataset{out.Parent,out.Staging,out.Artifacts,out.Database}{
  storage=max(storage,pct(x.Used,x.Quota));storage=max(storage,pct(x.Quota-min64(x.Available,x.Quota),x.Quota))
 }
 if out.Pool.Available<=c.PoolReserve{storage=100}else{storage=max(storage,pct(c.PoolReserve,out.Pool.Available))}
 out.Pressure=pressure.Sample{At:at,CPUPercent:max(out.HostCPU,out.JailCPU),MemoryPercent:max(out.JailMemory,out.HostMemoryPressure),StoragePercent:storage,Pending:pending}
 if ctx.Err()!=nil||time.Since(at)>c.Timeout{return Reading{},errors.New("host sample exceeded deadline")}
 return out,nil
}
