package sensorc1

import (
    "encoding/binary"
    "syscall"
)

// FreeBSD amd64 kern.cp_time is five native 64-bit long counters.
// syscall.Sysctl removes at most one trailing NUL (string API); restore
// it only for the exact expected short length. Other shapes fail closed
// and the existing bounded sysctl command is used as a fallback.
func nativeHostCPUCounters()(total,idle uint64,ok bool){
    raw,err:=syscall.Sysctl("kern.cp_time")
    if err!=nil{return 0,0,false}
    return decodeNativeCPUCounters(raw)
}

func decodeNativeCPUCounters(raw string)(total,idle uint64,ok bool){
    if len(raw)!=39&&len(raw)!=40{return 0,0,false}
    var b [40]byte
    copy(b[:],raw)
    for i:=0;i<5;i++{
        n:=binary.LittleEndian.Uint64(b[i*8:i*8+8])
        if n>uint64(1<<63-1)||n>^uint64(0)-total{return 0,0,false}
        total+=n
        if i==4{idle=n}
    }
    return total,idle,total>0
}
