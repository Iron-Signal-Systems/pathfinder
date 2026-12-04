package sensorc1

import (
    "syscall"
)

// FreeBSD amd64 kern.cp_time is five native 64-bit long counters.
// syscall.Sysctl removes at most one trailing NUL (string API); restore
// it only for the exact expected short length. Other shapes fail closed
// and the existing bounded sysctl command is used as a fallback.
func nativeHostCPUCounters()(total,idle uint64,ok bool){
    raw,err:=syscall.Sysctl("kern.cp_time")
    if err!=nil{return 0,0,false}
    return decodeFreeBSDAMD64CPUCounters(raw)
}

