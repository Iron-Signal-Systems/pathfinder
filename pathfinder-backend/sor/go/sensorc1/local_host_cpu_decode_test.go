package sensorc1

import (
    "encoding/binary"
    "testing"
)

func TestFreeBSDAMD64NativeCPUCounters(t *testing.T){
    var raw [40]byte
    for i,v:=range []uint64{100,20,30,40,810}{binary.LittleEndian.PutUint64(raw[i*8:i*8+8],v)}
    for _,n:=range []int{39,40}{
        total,idle,ok:=decodeFreeBSDAMD64CPUCounters(string(raw[:n]))
        if !ok||total!=1000||idle!=810{t.Fatalf("counter mismatch: %d %d %v",total,idle,ok)}
    }
    if _,_,ok:=decodeFreeBSDAMD64CPUCounters(string(raw[:38]));ok{t.Fatal("unsupported layout accepted")}
    for i:=range raw{raw[i]=255}
    if _,_,ok:=decodeFreeBSDAMD64CPUCounters(string(raw[:]));ok{t.Fatal("invalid counters accepted")}
}
