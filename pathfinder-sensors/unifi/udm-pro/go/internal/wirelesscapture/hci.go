// Package wirelesscapture converts actual controller reports into typed evidence.
// It does not initiate discovery, infer identities, or reconstruct fragments.
package wirelesscapture

import (
 "encoding/binary"
 "encoding/hex"
 "errors"
 "fmt"
 "math"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
)

var ErrMalformed=errors.New("malformed wireless controller report")

type Scope struct {
 Sensor,Instance,Interface string
 Radio *string
 WindowSeconds int32
}
type Reports struct{
 LE []w.LERecord
 Classic []w.ClassicRecord
 Unsupported bool
}
func ptr[T any](v T)*T{return &v}
func le16(p []byte)uint16{return binary.LittleEndian.Uint16(p)}
func reverseHex(p []byte)string{
 b:=append([]byte(nil),p...)
 for i,j:=0,len(b)-1;i<j;i,j=i+1,j-1{b[i],b[j]=b[j],b[i]}
 return hex.EncodeToString(b)
}
func report[T w.Facts](s Scope,ns int64,kind,state string,f T)w.Record[T]{
 width:=int64(s.WindowSeconds)*1000000000
 start:=ns-ns%width
 if ns%width<0{start-=width}
 return w.Record[T]{SchemaVersion:1,SensorID:s.Sensor,CaptureInstance:s.Instance,InterfaceName:s.Interface,RadioID:s.Radio,CaptureMethod:"passive_report",TimestampSource:"host_receive",Kind:kind,DecodeState:state,WindowStartNS:start,WindowSeconds:s.WindowSeconds,FirstNS:ns,LastNS:ns,Count:1,Facts:f}
}
func measurement(v byte)*w.Measurement{
 if v==127{return nil}
 n:=int32(int8(v))
 return &w.Measurement{Count:1,MinimumDBM:n,MaximumDBM:n,SumDBM:int64(n)}
}
func leAddress(t byte,b []byte)(*w.Address,bool){
 var kind string
 switch t{case 0:kind="public";case 1:kind="random";case 2:kind="public_identity";case 3:kind="random_identity";case 255:return &w.Address{Kind:"anonymous"},true;default:kind="unspecified"}
 return &w.Address{Kind:kind,ValueHex:ptr(reverseHex(b))},kind!="unspecified"
}
type adFacts struct{
 name *string
 appearance *uint16
 flags *uint8
 services []w.ServiceUUID
 company []uint16
 descriptors []w.ADDescriptor
 partial bool
}
func decodeAD(p []byte)adFacts{
 f:=adFacts{descriptors:[]w.ADDescriptor{}}
 // Multiple names or scalar fields cannot be represented exactly in a
 // single scalar: retain descriptors, omit ambiguous scalar, mark partial.
 names,appearances,flags:=0,0,0
 for len(p)>0{
  n:=int(p[0]);p=p[1:]
  if n==0{for _,v:=range p{if v!=0{f.partial=true}};break}
  if len(p)==0{f.partial=true;break}
  if len(f.descriptors)>=w.MaxChildren{f.partial=true;break}
  typ:=p[0];desc:=w.ADDescriptor{ADType:typ,DeclaredLength:uint8(n),DecodeState:"complete"}
  if n>len(p){desc.DecodeState="truncated";f.descriptors=append(f.descriptors,desc);f.partial=true;break}
  data:=p[1:n];p=p[n:]
  bad:=false
  switch typ{
  case 0x08,0x09:
   names++;if names==1{f.name=ptr(hex.EncodeToString(data))}else{f.name=nil;bad=true}
  case 0x01:
   flags++;if len(data)==1&&flags==1{f.flags=ptr(data[0])}else{f.flags=nil;bad=true}
  case 0x19:
   appearances++;if len(data)==2&&appearances==1{f.appearance=ptr(le16(data))}else{f.appearance=nil;bad=true}
  case 0x02,0x03,0x04,0x05,0x06,0x07:
   width:=2;if typ>=4{width=4};if typ>=6{width=16}
   if len(data)%width!=0||len(f.services)+len(data)/width>w.MaxChildren{bad=true;break}
   for i:=0;i<len(data);i+=width{f.services=append(f.services,w.ServiceUUID{Width:uint8(width*8),BytesHex:reverseHex(data[i:i+width])})}
  case 0xff:
   if len(data)<2||len(f.company)>=w.MaxChildren{bad=true}else{f.company=append(f.company,le16(data))}
  }
  if bad{desc.DecodeState="partial";f.partial=true}
  f.descriptors=append(f.descriptors,desc)
 }
 return f
}

// DecodeHCI accepts exactly an HCI Event packet (event code, length,
// parameters), without an H4 prefix. A malformed envelope yields no
// partial publication; unsupported events are explicitly distinguishable.
// Linux monitor delivery proves a controller report, not passive RF mode.
func DecodeHCI(s Scope,ns int64,p []byte)(Reports,error){
 var out Reports
 if s.WindowSeconds<1||s.WindowSeconds>3600||3600%s.WindowSeconds!=0||ns<math.MinInt64+3600*1000000000||ns>math.MaxInt64-3600*1000000000||len(p)<2||int(p[1])!=len(p)-2{return out,ErrMalformed}
 code:=p[0];p=p[2:]
 switch code{
 case 0x3e:
  if len(p)<1{return out,ErrMalformed}
  sub:=p[0];p=p[1:]
  if sub!=0x02&&sub!=0x0d{return Reports{Unsupported:true},nil}
  if len(p)<1||p[0]==0{return out,ErrMalformed};n:=int(p[0]);p=p[1:]
  for i:=0;i<n;i++{
   var f w.LEFacts;var data []byte;var rssi,tx *w.Measurement;kind,state:="advertisement","complete";var known bool
   if sub==0x02{
    if len(p)<10{return Reports{},ErrMalformed}
    size:=int(p[8]);if size>31||len(p)<10+size||p[0]>4{return Reports{},ErrMalformed}
    f.EventBits=ptr(uint16(p[0]));if p[0]==4{kind="scan_response"}
    f.Address,known=leAddress(p[1],p[2:8]);if !known{state="partial"}
    data=p[9:9+size];rssi=measurement(p[9+size]);p=p[10+size:]
   }else{
    if len(p)<24{return Reports{},ErrMalformed}
    size:=int(p[23]);if len(p)<24+size{return Reports{},ErrMalformed}
    bits:=le16(p[:2]);f.EventBits=ptr(bits);if bits&8!=0{kind="scan_response"}
    f.Address,known=leAddress(p[2],p[3:9]);if !known{state="partial"}
    f.PrimaryPHY=ptr(p[9]);f.SecondaryPHY=ptr(p[10]);if p[11]!=255{f.AdvertisingSID=ptr(p[11])}
    tx=measurement(p[12]);rssi=measurement(p[13]);f.PeriodicIntervalUnits=ptr(le16(p[14:16]))
    status:=uint8((bits>>5)&3);f.DataStatus=ptr(status)
    data=p[24:24+size];p=p[24+size:]
    // A fragmented report is not a complete AD structure. Do not
    // combine it with another report or parse bytes as a fresh prefix.
    if status!=0{state="partial";if status==2{state="truncated"};data=nil}
   }
   if data!=nil{
    ad:=decodeAD(data);f.NameHex=ad.name;f.Appearance=ad.appearance;f.Flags=ad.flags;f.Services=ad.services;f.ManufacturerIDs=ad.company;f.ADDescriptors=ad.descriptors
    if ad.partial&&state=="complete"{state="partial"}
   }
   rec:=report(s,ns,kind,state,f);rec.RSSI=rssi;rec.TxPower=tx
   if e:=w.Validate(rec,s.Sensor);e!=nil{return Reports{},fmt.Errorf("%w: %v",ErrMalformed,e)}
   out.LE=append(out.LE,rec)
  }
 case 0x2f:
  // Extended inquiry result: one fixed-size report with 240 EIR bytes.
  if len(p)!=255||p[0]!=1{return out,ErrMalformed};p=p[1:]
  f:=w.ClassicFacts{Address:&w.Address{Kind:"classic_bdaddr",ValueHex:ptr(reverseHex(p[:6]))},PageScanRepetitionMode:ptr(p[6]),ClassOfDevice:ptr(uint32(p[8])|uint32(p[9])<<8|uint32(p[10])<<16),ClockOffset:ptr(le16(p[11:13]))}
  ad:=decodeAD(p[14:]);f.NameHex=ad.name;f.Services=ad.services;f.EIRDescriptors=ad.descriptors
  state:="complete";if ad.partial{state="partial"}
  if len(ad.company)==1{f.CompanyIdentifier=ptr(ad.company[0])}else if len(ad.company)>1{state="partial"}
  rec:=report(s,ns,"extended_inquiry_result",state,f);rec.RSSI=measurement(p[13])
  if e:=w.Validate(rec,s.Sensor);e!=nil{return Reports{},fmt.Errorf("%w: %v",ErrMalformed,e)}
  out.Classic=append(out.Classic,rec);p=nil
 default:return Reports{Unsupported:true},nil
 }
 if len(p)!=0{return Reports{},ErrMalformed}
 return out,nil
}
