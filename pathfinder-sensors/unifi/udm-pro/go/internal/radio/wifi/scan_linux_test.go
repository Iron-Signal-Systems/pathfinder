//go:build linux && (amd64 || arm64)

package wifi

import (
 "testing"
 "encoding/binary"
)
func TestScanMulticastGroup(t *testing.T){
 group:=append(encodeAttr(1,[]byte("scan\x00")),encodeAttr(2,bytes32(17))...)
 id,e:=scanGroup(encodeAttr(1|0x8000,group))
 if e!=nil||id!=17{t.Fatalf("%d %v",id,e)}
 if _,e=scanGroup(encodeAttr(1,encodeAttr(1,[]byte("scan\x00"))));e==nil{t.Fatal("missing group id accepted")}
}
func TestScanNotifications(t *testing.T){
 for _,tc:=range []struct{cmd byte;index uint32;want string}{{34,2,"results"},{35,2,"aborted"},{34,3,""},{33,2,""}}{
  raw:=append([]byte{tc.cmd,1,0,0},encodeAttr(attrIfindex,bytes32(tc.index))...)
  got,e:=notification(raw,2)
  if e!=nil||got!=tc.want{t.Fatalf("%+v %s %v",tc,got,e)}
 }
 b:=append([]byte{34,1,0,0},encodeAttr(attrIfindex,[]byte{1})...)
 if _,e:=notification(b,2);e==nil{t.Fatal("malformed index")}
}
func TestPassiveRequestHasNoSSIDs(t *testing.T){
 req:=request(42,cmdTriggerScan,1,4,2,7,encodeAttr(attrIfindex,bytes32(2)))
 if binary.LittleEndian.Uint32(req)!=uint32(len(req)){t.Fatal("length")}
 a,e:=attributes(req[20:])
 if e!=nil||len(a)!=1||a[0].rawType!=attrIfindex{t.Fatal(a,e)}
}
