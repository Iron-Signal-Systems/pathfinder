package wifi

import(
 "encoding/binary"
 "encoding/hex"
 "errors"
 "testing"
 "time"
)
func attr(k uint16,v []byte)[]byte{
 n:=len(v)+4
 b:=make([]byte,(n+3)&^3)
 binary.LittleEndian.PutUint16(b,uint16(n))
 binary.LittleEndian.PutUint16(b[2:],k)
 copy(b[4:],v)
 return b
}
func bytes32(v uint32)[]byte{b:=make([]byte,4);binary.LittleEndian.PutUint32(b,v);return b}
func fixture(inner []byte)[]byte{
 b:=attr(1,[]byte{2,0,0,0,0,1})
 b=append(b,inner...)
 return append(attr(attrIfindex,bytes32(2)),attr(attrBSS|0x8000,b)...)
}
func TestBSS(t *testing.T){
 at:=time.Unix(20,0)
 signal:=int32(-6700)
 ies:=[]byte{0,0,48,2,1,0,221,1,7,221,1,8}
 inner:=attr(2,bytes32(2422))
 inner=append(inner,attr(7,bytes32(uint32(signal)))...)
 inner=append(inner,attr(10,bytes32(4000))...)
 inner=append(inner,attr(6,ies)...)
 inner=append(inner,attr(11,[]byte{0,1,'X'})...)
 inner=append(inner,attr(99,[]byte{5,6})...)
 b:=fixture(inner)
 d,e:=DecodeBSS(b,2,at)
 if e!=nil||d==nil{t.Fatal(e)}
 if d.BSSID!="02:00:00:00:00:01"||d.FrequencyMHz==nil||*d.FrequencyMHz!=2422||d.SignalMBM==nil||*d.SignalMBM!=-6700||d.SeenMSAgo==nil||*d.SeenMSAgo!=4000||d.LastSeenBootNS!=nil||!d.ReadAt.Equal(at){t.Fatalf("%+v",d)}
 if d.InformationElements.RawHex!=hex.EncodeToString(ies)||len(d.InformationElements.Values)!=4||d.InformationElements.Values[0].ValueHex!=""||d.InformationElements.Values[3].ValueHex!="08"||d.BeaconElements.Values[0].ValueHex!="58"{t.Fatalf("%+v",d)}
 if d.RawBSSHex!=hex.EncodeToString(append(attr(1,[]byte{2,0,0,0,0,1}),inner...)){t.Fatal("raw BSS evidence changed")}
}
func TestMalformed(t *testing.T){
 at:=time.Unix(1,0)
 d,e:=DecodeBSS(fixture(attr(6,[]byte{0,4,1})),2,at)
 if e!=nil||d.InformationElements.State!="malformed"||d.InformationElements.RawHex!="000401"{t.Fatalf("%+v %v",d,e)}
 for _,b:=range [][]byte{nil,{1,0,0,0},fixture(attr(7,[]byte{1})),fixture(attr(1,[]byte{1,2,3,4,5,6})),fixture(attr(2|0x4000,bytes32(1)))}{
  if _,e:=DecodeBSS(b,2,at);!errors.Is(e,ErrMalformed){t.Fatal(e)}
 }
 if _,e:=DecodeBSS(fixture(nil),3,at);!errors.Is(e,ErrMalformed){t.Fatal(e)}
}
func FuzzDecodeBSS(f *testing.F){
 f.Add(fixture(attr(6,[]byte{0,1,'X'})))
 f.Add([]byte{})
 f.Fuzz(func(t *testing.T,b []byte){_,_=DecodeBSS(b,2,time.Unix(1,0))})
}
