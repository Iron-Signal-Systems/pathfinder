package wirelesscapture
import("testing";w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1")
var scope=Scope{Sensor:"pi-zero2",Instance:"fixture",Interface:"hci0",WindowSeconds:300}
func packet(code byte,p []byte)[]byte{return append([]byte{code,byte(len(p))},p...)}
func TestLegacyLE(t *testing.T){
 data:=[]byte{2,1,6,3,3,0x0d,0x18,3,0xff,0x4c,0,2,9,'A'}
 one:=append([]byte{0,1,6,5,4,3,2,1,byte(len(data))},data...);one=append(one,0xc4)
 two:=[]byte{4,0,1,2,3,4,5,6,0,127}
 p:=packet(0x3e,append(append([]byte{2,2},one...),two...))
 got,e:=DecodeHCI(scope,123,p);if e!=nil||len(got.LE)!=2{t.Fatal(got,e)}
 a,b:=got.LE[0],got.LE[1]
 if a.Facts.Address.Kind!="random"||*a.Facts.Address.ValueHex!="010203040506"||a.RSSI.SumDBM!=-60||a.Facts.Services[0].BytesHex!="180d"||a.Facts.ManufacturerIDs[0]!=76||*a.Facts.NameHex!="41"||b.Kind!="scan_response"||b.RSSI!=nil||a.Count!=1{t.Fatal(got)}
 if _,e=w.Encode(a);e!=nil{t.Fatal(e)}
 for i:=0;i<len(p);i++{if got,e:=DecodeHCI(scope,123,p[:i]);e==nil||len(got.LE)!=0{t.Fatal("truncated packet admitted",i)}}
 p=append(p,0);p[1]++;if got,e:=DecodeHCI(scope,123,p);e==nil||len(got.LE)!=0{t.Fatal("trailing bytes admitted")}
}
func TestExtendedLE(t *testing.T){
 p:=make([]byte,24);p[0]=0x28;p[2]=255;p[9]=1;p[10]=2;p[11]=255;p[12]=127;p[13]=0xb0;p[23]=3
 p=append(p,2,9,'X')
 got,e:=DecodeHCI(scope,123,packet(0x3e,append([]byte{0x0d,1},p...)));if e!=nil||len(got.LE)!=1{t.Fatal(got,e)}
 a:=got.LE[0]
 if a.Kind!="scan_response"||a.DecodeState!="partial"||a.Facts.Address.Kind!="anonymous"||a.Facts.Address.ValueHex!=nil||a.Facts.NameHex!=nil||a.Facts.ADDescriptors!=nil||a.TxPower!=nil||a.RSSI.SumDBM!=-80{t.Fatal(a)}
}
func TestClassicEIR(t *testing.T){
 p:=make([]byte,255);p[0]=1;copy(p[1:7],[]byte{6,5,4,3,2,1});p[7]=1;p[9]=0x04;p[10]=0x02;p[11]=0x01;p[14]=0xce
 copy(p[15:],[]byte{3,3,0x01,0x11,3,9,'P','i',3,0xff,0x4c,0})
 got,e:=DecodeHCI(scope,123,packet(0x2f,p));if e!=nil||len(got.Classic)!=1{t.Fatal(got,e)}
 a:=got.Classic[0]
 if *a.Facts.Address.ValueHex!="010203040506"||*a.Facts.ClassOfDevice!=0x010204||a.RSSI.SumDBM!=-50||*a.Facts.CompanyIdentifier!=76||*a.Facts.NameHex!="5069"||a.Facts.Services[0].BytesHex!="1101"{t.Fatal(a)}
}
func TestAmbiguousFields(t *testing.T){
 a:=decodeAD([]byte{2,9,'A',2,8,'B',4,3,1})
 if !a.partial||a.name!=nil||len(a.descriptors)!=3||a.descriptors[2].DecodeState!="truncated"{t.Fatal(a)}
}
