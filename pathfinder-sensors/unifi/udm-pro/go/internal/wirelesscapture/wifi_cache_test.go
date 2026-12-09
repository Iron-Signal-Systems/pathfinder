package wirelesscapture
import(
 "encoding/hex"
 "testing"
 "time"
 native "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wireless"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
)
func TestWiFiCacheProvenanceAndExactFields(t *testing.T){
 mbm:=int32(-3800);freq:=uint32(2462);age:=uint32(500);boot:=uint64(123)
 ies:=[]byte{0,3,'A','P','1',3,1,11,48,20,1,0,0,15,172,4,1,0,0,15,172,4,1,0,0,15,172,2,0,0,255,1,42}
 b:=native.WiFiBSS{InterfaceIndex:2,ReadAt:time.Unix(100,12).UTC(),Source:"nl80211_bss_cache",BSSID:"02:00:00:00:00:01",SignalMBM:&mbm,FrequencyMHz:&freq,SeenMSAgo:&age,LastSeenBootNS:&boot,InformationElements:&native.WiFiElements{RawHex:hex.EncodeToString(ies),State:"complete"}}
 s:=Scope{Sensor:"pi-zero2",Instance:"boot",Interface:"wlan0",WindowSeconds:300}
 r,e:=DecodeWiFiCache(s,b);if e!=nil{t.Fatal(e)}
 if r.Kind!="cache_read"||r.CaptureMethod!="cached_report"||r.TimestampSource!="api_report"||r.FirstNS!=b.ReadAt.UnixNano()||r.LastNS!=r.FirstNS||r.Count!=1||r.RSSI.SumDBM!=-38||*r.Facts.SSIDHex!="415031"||*r.Facts.AdvertisedChannel!=11||*r.Facts.GroupCipherHex!="000fac04"||r.Facts.AKMSuites[0]!="000fac02"||*r.Facts.IEDescriptors[3].ExtensionID!=42{t.Fatal(r)}
 raw,e:=w.Encode(r);if e!=nil{t.Fatal(e)};if _,e=w.Decode[w.WiFiFacts](raw,s.Sensor);e!=nil{t.Fatal(e)}
 mbm=-3812;b.InformationElements.RawHex="0001410001420301"
 r,e=DecodeWiFiCache(s,b);if e!=nil||r.RSSI!=nil||r.Facts.SSIDHex!=nil||r.DecodeState!="partial"{t.Fatal(r,e)}
}
