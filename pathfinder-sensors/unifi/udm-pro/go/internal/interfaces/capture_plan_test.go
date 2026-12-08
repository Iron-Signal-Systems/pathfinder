package interfaces

import "testing"

func TestCapturePlan(t *testing.T){
 link:=func(name string,index,mtu int,typ uint16,known,up bool)CaptureLink{return CaptureLink{Interface:Interface{Name:name,Index:index,MTU:mtu,AdminUp:up},HardwareType:typ,HardwareTypeKnown:known}}
 links:=[]CaptureLink{link("usb0",3,1500,1,true,true),link("lo",1,65536,772,true,true),link("eth0",2,9216,1,true,true),link("wlan0",4,1500,1,true,true),link("tun0",5,1500,65534,true,true),link("eth1",6,9000,1,true,false),link("unknown",7,1500,1,false,true)}
 out,e:=PlanEthernetCapture(links);if e!=nil{t.Fatal(e)}
 if len(out)!=7||out[0].Reason!="loopback_adapter_required"||!out[1].Eligible||out[1].MTU!=9216||!out[2].Eligible||out[2].MTU!=1500||!out[3].Eligible||out[4].Eligible||out[5].Eligible||out[6].Eligible{t.Fatalf("%+v",out)}
 if _,e=PlanEthernetCapture(append(links,links[0]));e==nil{t.Fatal("duplicate accepted")}
}
