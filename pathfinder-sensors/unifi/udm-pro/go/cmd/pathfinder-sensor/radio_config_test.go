package main
import("testing";"runtime")
func TestWirelessCandidateConfig(t *testing.T){
 if runtime.GOOS!="linux"||(runtime.GOARCH!="amd64"&&runtime.GOARCH!="arm64"){t.Skip("Linux radio candidate")}
 lane:=managedLaneConfig{BatchBytes:4<<20,BatchRecords:2500,ReleaseBytes:32<<20,RolloverSeconds:300,SyncSeconds:15}
 c:=managedConfig{SensorID:"pi-zero2",ObservationSchema:"7",Root:"/var/lib/pathfinder-radio-test",MinFreeBytes:1<<30,SettlementReserveBytes:1<<20,Interfaces:[]string{"eth0"},ObservationQueue:1024,PacketSocketBytes:4<<20,HealthIntervalSeconds:60,Lanes:map[string]managedLaneConfig{"observations":{BatchSafetyBytes:4<<20,BatchRecords:2500,ReleaseBytes:32<<20,RolloverSeconds:300,SyncSeconds:15,LinkReleases:true},"health":lane,"wifi":lane}}
 if err:=c.validate();err==nil{t.Fatal("radio lane without configuration")}
 c.WiFi=&managedWiFiConfig{Interface:"wlan0",IntervalSeconds:60,OperationTimeoutSeconds:25,PassiveScan:true,WindowSeconds:300,SummaryFlushSeconds:15,SummaryMaxEntries:4096,SummaryMaxKeyBytes:2<<20}
 if err:=c.validate();err!=nil{t.Fatal(err)}
 c.Bluetooth=&managedBluetoothConfig{Controller:0,LESec:90,ClassicSec:30,OperationTimeoutSeconds:10,BusSocket:"/run/dbus/system_bus_socket",WindowSeconds:300,SummaryFlushSeconds:15,SummaryMaxEntries:4096,SummaryMaxKeyBytes:2<<20}
 if err:=c.validate();err==nil{t.Fatal("radio configuration without lane")}
 c.Lanes["bluetooth_classic"]=lane
 if err:=c.validate();err==nil{t.Fatal("missing LE lane accepted")}
 c.Lanes["bluetooth_le"]=lane
 if err:=c.validate();err!=nil{t.Fatal(err)}
 c.Bluetooth.LESec=0;c.Bluetooth.ClassicSec=0
 if err:=c.validate();err==nil{t.Fatal("empty Bluetooth schedule accepted")}
}
