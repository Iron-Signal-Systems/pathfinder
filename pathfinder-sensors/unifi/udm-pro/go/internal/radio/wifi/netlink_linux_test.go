//go:build linux && (amd64 || arm64)

package wifi

import (
 "encoding/binary"
 "errors"
 "syscall"
 "testing"
)
func TestNativeRequest(t *testing.T){
 b:=request(42,cmdGetScan,1,syscall.NLM_F_DUMP,2,7,encodeAttr(attrIfindex,[]byte{2,0,0,0}))
 m,e:=syscall.ParseNetlinkMessage(b)
 if e!=nil||len(m)!=1{t.Fatal(e)}
 h:=m[0].Header
 if h.Type!=42||h.Seq!=2||h.Pid!=7||h.Flags!=syscall.NLM_F_DUMP|syscall.NLM_F_REQUEST||m[0].Data[0]!=cmdGetScan{t.Fatal(h)}
 a,e:=attributes(m[0].Data[4:]);if e!=nil||len(a)!=1||binary.LittleEndian.Uint32(a[0].value)!=2{t.Fatal(a,e)}
}
func TestKernelStatus(t *testing.T){
 if kernelStatus([]byte{0,0,0,0})!=nil{t.Fatal("zero status")}
 v:=int32(-int(syscall.EPERM))
 b:=make([]byte,4);binary.LittleEndian.PutUint32(b,uint32(v))
 if !errors.Is(kernelStatus(b),syscall.EPERM){t.Fatal("errno lost")}
 if kernelStatus(nil)==nil{t.Fatal("short status accepted")}
}
