//go:build linux || freebsd || darwin

package sender

import(
 "os"
 "strconv"
 "strings"
)

type integrationIO struct{read,write,cancelled,wchar uint64}
func integrationProcIO()(integrationIO,bool){
 // Linux process accounting, not physical device I/O. Non-Linux
 // environments may lack procfs; report unavailable rather than zero.
 b,err:=os.ReadFile("/proc/self/io");if err!=nil{return integrationIO{},false}
 values:=map[string]uint64{}
 for _,line:=range strings.Split(string(b),"\n"){
  fields:=strings.Fields(line);if len(fields)!=2{continue}
  n,err:=strconv.ParseUint(fields[1],10,64);if err==nil{values[strings.TrimSuffix(fields[0],":")]=n}
 }
 for _,key:=range []string{"read_bytes","write_bytes","cancelled_write_bytes","wchar"}{if _,ok:=values[key];!ok{return integrationIO{},false}}
 return integrationIO{values["read_bytes"],values["write_bytes"],values["cancelled_write_bytes"],values["wchar"]},true
}
func integrationPeakRSS()(uint64,bool){
 b,err:=os.ReadFile("/proc/self/status");if err!=nil{return 0,false}
 for _,line:=range strings.Split(string(b),"\n"){
  f:=strings.Fields(line)
  if len(f)==3&&f[0]=="VmHWM:"&&f[2]=="kB"{n,err:=strconv.ParseUint(f[1],10,64);return n,err==nil}
 }
 return 0,false
}
