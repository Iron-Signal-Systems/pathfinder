package wirelesscapture

import(
 "encoding/binary"
 "encoding/hex"
 "math"
 "time"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
 native "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wireless"
)

// DecodeWiFiCache emits a read-time cache sample, never a claimed fresh
// beacon, probe response, association or RF timestamp. Boot-relative
// last-seen, TSF and coarse age are not converted into UTC or invented
// measurements. Only the primary kernel IE list enters the canonical facts.
func DecodeWiFiCache(s Scope,b native.WiFiBSS)(w.WiFiRecord,error){
 var zero w.WiFiRecord
 ns:=b.ReadAt.UnixNano()
 if b.Source!="nl80211_bss_cache"||b.ReadAt.IsZero()||b.InterfaceIndex==0||b.InterfaceIndex>math.MaxInt32||s.WindowSeconds<1||s.WindowSeconds>3600||3600%s.WindowSeconds!=0||ns<math.MinInt64+3600*1000000000||ns>math.MaxInt64-3600*1000000000||!b.ReadAt.Equal(timeFromNS(ns)){return zero,ErrMalformed}
 f:=w.WiFiFacts{BSSID:ptr(b.BSSID),CapabilityBits:b.Capability}
 state:="complete"
 if b.FrequencyMHz!=nil{if *b.FrequencyMHz>0&&*b.FrequencyMHz<=math.MaxInt32{f.ObservedFrequencyMHz=ptr(int32(*b.FrequencyMHz))}else{state="partial"}}
 if e:=b.InformationElements;e!=nil{
  raw,err:=hex.DecodeString(e.RawHex);if err!=nil{return zero,ErrMalformed}
  if !decodeWiFiIE(raw,&f)||e.State!="complete"{state="partial"}
 }
 r:=report(s,ns,"cache_read",state,f)
 r.CaptureMethod="cached_report";r.TimestampSource="api_report"
 r.InterfaceIndex=ptr(int32(b.InterfaceIndex))
 // Canonical v1 can represent integral dBm only. Do not round mBm
 // measurements or treat an unspecified relative signal as dBm.
 if b.SignalMBM!=nil{
  if *b.SignalMBM%100==0{v:=*b.SignalMBM/100;r.RSSI=&w.Measurement{Count:1,MinimumDBM:v,MaximumDBM:v,SumDBM:int64(v)}}else{r.DecodeState="partial"}
 }
 if e:=w.Validate(r,s.Sensor);e!=nil{return zero,e}
 return r,nil
}
func timeFromNS(ns int64)time.Time{return time.Unix(0,ns).UTC()}

// Source-order descriptors preserve the declared length and extension ID.
// Scalar ambiguity is omitted and marked partial, never first/last guessed.
func decodeWiFiIE(raw []byte,f *w.WiFiFacts)bool{
 f.IEDescriptors=[]w.IEDescriptor{}
 good:=true
 ssid,channel,rsn:=0,0,0
 for len(raw)>0{
  if len(raw)<2||len(f.IEDescriptors)>=w.MaxChildren{return false}
  id,n:=raw[0],int(raw[1]);raw=raw[2:]
  d:=w.IEDescriptor{ElementID:id,DeclaredLength:uint8(n),DecodeState:"complete"}
  if n>len(raw){d.DecodeState="truncated";if id==255&&len(raw)>0{d.ExtensionID=ptr(raw[0])};f.IEDescriptors=append(f.IEDescriptors,d);return false}
  value:=raw[:n];raw=raw[n:]
  bad:=false
  switch id{
  case 0:
   ssid++;if ssid==1&&n<=32{f.SSIDHex=ptr(hex.EncodeToString(value))}else{f.SSIDHex=nil;bad=true}
  case 3:
   channel++;if channel==1&&n==1{f.AdvertisedChannel=ptr(value[0])}else{f.AdvertisedChannel=nil;bad=true}
  case 48:
   rsn++;if rsn!=1||!decodeRSN(value,f){clearRSN(f);bad=true}
  case 255:
   if n==0{bad=true}else{d.ExtensionID=ptr(value[0])}
  }
  if bad{d.DecodeState="partial";good=false}
  f.IEDescriptors=append(f.IEDescriptors,d)
 }
 return good
}
func clearRSN(f *w.WiFiFacts){f.RSNVersion=nil;f.RSNCapabilities=nil;f.GroupCipherHex=nil;f.GroupManagementCipherHex=nil;f.PairwiseCiphers=nil;f.AKMSuites=nil}
func decodeRSN(raw []byte,f *w.WiFiFacts)bool{
 if len(raw)<2{return false}
 f.RSNVersion=ptr(binary.LittleEndian.Uint16(raw[:2]));raw=raw[2:]
 if len(raw)==0{return true}
 if len(raw)<4{return false};f.GroupCipherHex=ptr(hex.EncodeToString(raw[:4]));raw=raw[4:]
 if len(raw)==0{return true}
 readSuites:=func()(list []string,ok bool){
  if len(raw)<2{return nil,false}
  count:=int(binary.LittleEndian.Uint16(raw[:2]));raw=raw[2:]
  if count>w.MaxChildren||count>len(raw)/4{return nil,false}
  list=make([]string,0,count)
  for i:=0;i<count;i++{list=append(list,hex.EncodeToString(raw[:4]));raw=raw[4:]}
  return list,true
 }
 var ok bool
 if f.PairwiseCiphers,ok=readSuites();!ok{return false}
 if len(raw)==0{return true}
 if f.AKMSuites,ok=readSuites();!ok{return false}
 if len(raw)==0{return true}
 if len(raw)<2{return false};f.RSNCapabilities=ptr(binary.LittleEndian.Uint16(raw[:2]));raw=raw[2:]
 if len(raw)==0{return true}
 if len(raw)<2{return false};n:=int(binary.LittleEndian.Uint16(raw[:2]));raw=raw[2:]
 if n>len(raw)/16{return false}
 // PMKID values are outside the canonical fact roster.
 raw=raw[n*16:]
 if len(raw)==0{return true}
 if len(raw)!=4{return false};f.GroupManagementCipherHex=ptr(hex.EncodeToString(raw));return true
}
