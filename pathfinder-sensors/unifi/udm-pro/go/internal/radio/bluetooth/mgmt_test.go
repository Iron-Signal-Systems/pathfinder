package bluetooth

import (
 "encoding/binary"
 "errors"
 "testing"
 "time"
)

func fixture(addrType,rssi byte,eir []byte) []byte {
 b:=make([]byte,20+len(eir))
 binary.LittleEndian.PutUint16(b,DeviceFound)
 binary.LittleEndian.PutUint16(b[2:],3)
 binary.LittleEndian.PutUint16(b[4:],uint16(len(b)-6))
 copy(b[6:],[]byte{6,5,4,3,2,1,addrType,rssi})
 binary.LittleEndian.PutUint32(b[14:],4)
 binary.LittleEndian.PutUint16(b[18:],uint16(len(eir)))
 copy(b[20:],eir)
 return b
}
func TestDeviceFound(t *testing.T){
 at:=time.Unix(1,2)
 b:=fixture(2,0xc0,[]byte{3,0xff,0x4c,0,2,9,'X',3,0xff,1,2})
 d,e:=Decode(b,at)
 if e!=nil||d==nil{t.Fatalf("%v",e)}
 if d.Address!="01:02:03:04:05:06"||d.Transport!="le"||d.Controller!=3||d.Flags!=4||d.RSSIDBm==nil||*d.RSSIDBm!=-64||d.ElementState!="complete"||len(d.Elements)!=3||d.Elements[0].ValueHex!="4c00"||d.Elements[2].ValueHex!="0102"||!d.ObservedAt.Equal(at){t.Fatalf("%+v",d)}
 b[20]=0
 if d.EIRHex!="03ff4c0002095803ff0102"{t.Fatal("aliased evidence")}
}
func TestUnknownAndMalformed(t *testing.T){
 at:=time.Unix(1,0)
 for _,typ:=range []byte{0,1,2,99}{
  d,e:=Decode(fixture(typ,127,[]byte{5,9,1}),at)
  if e!=nil||d==nil||d.RSSIDBm!=nil||d.ElementState!="malformed"||d.EIRHex!="050901"{t.Fatalf("%+v %v",d,e)}
  if typ==0&&d.Transport!="bredr"||typ==99&&d.Transport!="unknown"{t.Fatal(d.Transport)}
 }
 b:=fixture(0,0,nil)
 for i:=0;i<len(b);i++{if _,e:=Decode(b[:i],at);!errors.Is(e,ErrMalformed){t.Fatalf("length %d: %v",i,e)}}
 b[18]=1
 if _,e:=Decode(b,at);!errors.Is(e,ErrMalformed){t.Fatal(e)}
 b=fixture(0,0,nil);b[0]=1
 if d,e:=Decode(b,at);d!=nil||e!=nil{t.Fatalf("%+v %v",d,e)}
}
func FuzzDecode(f *testing.F){
 f.Add(fixture(1,200,[]byte{2,1,6}))
 f.Add([]byte{})
 f.Fuzz(func(t *testing.T,b []byte){_,_=Decode(b,time.Unix(1,0))})
}
