package wireless

import (
 "bytes"
 "testing"
 "time"
)
func wifiFixture()WiFiRecord{
 return WiFiRecord{SchemaVersion:Version,RecordType:"wifi_bss_cache",SensorID:"pi-zero2",BootID:"boot-1",AcquisitionID:"cycle-1",Interface:"wlan0",Evidence:WiFiBSS{InterfaceIndex:2,ReadAt:time.Date(2026,12,8,11,0,0,0,time.UTC),Source:"nl80211_bss_cache",BSSID:"02:00:00:00:00:01",RawBSSHex:"0a0001000200000000010000",InformationElements:&WiFiElements{RawHex:"000361626301",State:"malformed",Values:[]WiFiElement{{ID:0,ValueHex:"616263"}}}}}
}
func btFixture()BluetoothRecord{
 signal:=int8(-50)
 return BluetoothRecord{SchemaVersion:Version,RecordType:"bluetooth_discovery",SensorID:"pi-zero2",BootID:"boot-1",AcquisitionID:"event-1",Evidence:BluetoothDiscovery{Controller:0,ObservedAt:time.Date(2026,12,8,11,0,0,0,time.UTC),TimestampSource:"userspace_receive",Source:"linux_mgmt_device_found",Address:"02:00:00:00:00:02",AddressType:2,Transport:"le",RSSIRaw:signal,RSSIDBm:&signal,EIRHex:"020106020106",Elements:[]BluetoothElement{{Type:1,ValueHex:"06"},{Type:1,ValueHex:"06"}},ElementState:"complete"}}
}
func TestWiFiCanonical(t *testing.T){
 r:=wifiFixture();b,e:=AppendWiFi(nil,r);if e!=nil{t.Fatal(e)}
 if _,e=DecodeWiFi(b);e!=nil{t.Fatal(e)}
 if _,e=DecodeWiFi(append([]byte(" "),b...));e==nil{t.Fatal("noncanonical accepted")}
 if _,e=DecodeWiFi(bytes.Replace(b,[]byte(`"schema_version":"1"`),[]byte(`"schema_version":"1","schema_version":"1"`),1));e==nil{t.Fatal("duplicate accepted")}
 r.Evidence.InformationElements.State="complete"
 if _,e=AppendWiFi(nil,r);e==nil{t.Fatal("incorrect malformed state accepted")}
}
func TestBluetoothCanonical(t *testing.T){
 r:=btFixture();b,e:=AppendBluetooth(nil,r);if e!=nil{t.Fatal(e)}
 if _,e=DecodeBluetooth(b);e!=nil{t.Fatal(e)}
 r.Evidence.Elements=r.Evidence.Elements[:1]
 if _,e=AppendBluetooth(nil,r);e==nil{t.Fatal("duplicate elements lost")}
 r=btFixture();r.Evidence.RSSIRaw=127
 if _,e=AppendBluetooth(nil,r);e==nil{t.Fatal("invented RSSI accepted")}
 r.Evidence.RSSIDBm=nil
 if _,e=AppendBluetooth(nil,r);e!=nil{t.Fatal(e)}
 r.Evidence.Transport="bredr"
 if _,e=AppendBluetooth(nil,r);e==nil{t.Fatal("transport mismatch")}
}
