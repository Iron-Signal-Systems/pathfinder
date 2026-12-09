package interfaces

import "testing"

func TestCaptureReconcile(t *testing.T){
 a:=CaptureLink{Interface:Interface{Name:"eth0",Index:2,AdminUp:true,MTU:9216,HardwareAddr:"02:00:00:00:00:01"},HardwareType:1,HardwareTypeKnown:true}
 b:=CaptureLink{Interface:Interface{Name:"wlan0",Index:3,AdminUp:true,MTU:1500},HardwareType:1,HardwareTypeKnown:true}
 p,e:=ReconcileEthernetWorkers(nil,[]CaptureLink{b,a},4)
 if e!=nil||len(p.Start)!=2||p.Start[0].Name!="eth0"{t.Fatalf("%+v %v",p,e)}
 current:=p.Start
 a.Interface.Addresses=[]string{"192.0.2.1/24"}
 p,e=ReconcileEthernetWorkers(current,[]CaptureLink{a,b},4)
 if e!=nil||len(p.Keep)!=2||len(p.Stop)!=0||len(p.Start)!=0{t.Fatalf("%+v %v",p,e)}
 a.Interface.MTU=9000
 b.Interface.AdminUp=false
 c:=CaptureLink{Interface:Interface{Name:"usb0",Index:4,AdminUp:true,MTU:1500},HardwareType:1,HardwareTypeKnown:true}
 p,e=ReconcileEthernetWorkers(current,[]CaptureLink{a,b,c},4)
 if e!=nil||len(p.Stop)!=2||len(p.Start)!=2||p.Start[0].MTU!=9000||p.Start[1].Name!="usb0"{t.Fatalf("%+v %v",p,e)}
 a.Interface.HardwareAddr="02:00:00:00:00:02"
 p,e=ReconcileEthernetWorkers(current,[]CaptureLink{a},4)
 if e!=nil||len(p.Start)!=1||len(p.Stop)!=2{t.Fatalf("%+v %v",p,e)}
 if _,e=ReconcileEthernetWorkers(current,[]CaptureLink{a,c},1);e==nil{t.Fatal("worker limit silently exceeded")}
}
