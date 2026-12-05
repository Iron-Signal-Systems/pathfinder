package main

import(
 "testing"
)
func TestManagedConfigurationRequiresIndependentBounds(t *testing.T){
 c:=managedConfig{SensorID:"Gateway",Root:"/var/lib/pathfinder-managed",MinFreeBytes:1<<30,SettlementReserveBytes:1<<20,Interfaces:[]string{"eth0"},ObservationQueue:8192,PacketSocketBytes:8<<20,ConntrackSocketBytes:8<<20,IdentityIntervalSeconds:60,HealthIntervalSeconds:60,LeasePath:"/run/dnsmasq.lease",Lanes:map[string]managedLaneConfig{}}
 for _,s:=range managedStreams{c.Lanes[s]=managedLaneConfig{BatchBytes:4<<20,BatchRecords:2500,ReleaseBytes:32<<20,RolloverSeconds:300,SyncSeconds:1}}
 if err:=c.validate();err!=nil{t.Fatal(err)}
 delete(c.Lanes,"health")
 if err:=c.validate();err==nil{t.Fatal("missing lane accepted")}
}
