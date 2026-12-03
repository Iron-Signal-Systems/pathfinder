package sensorc1

import (
    "context"
    "os/exec"
    "runtime"
    "strconv"
    "strings"
    "sync"
    "time"
)

// Sample the host aggregate, not only this jail's Go process. Cache once
// per second across controllers. This is outside the record processing path.
// The development executable only runs on FreeBSD; non-FreeBSD builds use
// a deterministic neutral sample for portable CI.
var localCPUState struct{
    sync.Mutex
    at time.Time
    total,idle uint64
    busy float64
    known,baseline bool
}
func localHostCPU()(float64,bool){
    if runtime.GOOS!="freebsd"{return 0,true}
    s:=&localCPUState
    s.Lock();defer s.Unlock()
    if time.Since(s.at)<time.Second{return s.busy,s.known}
    s.at=time.Now()
    ctx,cancel:=context.WithTimeout(context.Background(),500*time.Millisecond)
    defer cancel()
    raw,err:=exec.CommandContext(ctx,"/sbin/sysctl","-n","kern.cp_time").Output()
    if err!=nil{s.known=false;s.baseline=false;return 0,false}
    fields:=strings.Fields(string(raw))
    if len(fields)!=5{s.known=false;s.baseline=false;return 0,false}
    var total,idle uint64
    for i,f:=range fields{
        n,e:=strconv.ParseUint(f,10,64)
        if e!=nil{s.known=false;s.baseline=false;return 0,false}
        total+=n
        if i==4{idle=n}
    }
    s.known=false
    if s.baseline&&total>s.total&&idle>=s.idle&&idle-s.idle<=total-s.total{
        s.busy=100*(1-float64(idle-s.idle)/float64(total-s.total))
        s.known=true
    }
    s.total,s.idle,s.baseline=total,idle,true
    return s.busy,s.known
}
