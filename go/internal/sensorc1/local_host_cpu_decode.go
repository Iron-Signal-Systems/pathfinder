package sensorc1

import "encoding/binary"

func decodeFreeBSDAMD64CPUCounters(raw string)(total,idle uint64,ok bool){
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
