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

func TestManagedPassiveProfile(t *testing.T){
 c:=managedConfig{SensorID:"pi-zero2",Root:"/var/lib/pathfinder-managed",MinFreeBytes:1<<30,SettlementReserveBytes:1<<20,Interfaces:[]string{"eth0"},ObservationQueue:1024,PacketSocketBytes:4<<20,HealthIntervalSeconds:60,Lanes:map[string]managedLaneConfig{}}
 for _,s:=range []string{"observations","health"}{c.Lanes[s]=managedLaneConfig{BatchBytes:4<<20,BatchRecords:2500,ReleaseBytes:32<<20,RolloverSeconds:300,SyncSeconds:15}}
 if err:=c.validate();err!=nil{t.Fatal(err)}
 c.ConntrackSocketBytes=4<<20
 if err:=c.validate();err==nil{t.Fatal("inactive conntrack settings accepted")}
 c.ConntrackSocketBytes=0;c.LeasePath="/run/lease"
 if err:=c.validate();err==nil{t.Fatal("inactive identity settings accepted")}
 c.LeasePath="";c.Lanes["unexpected"]=c.Lanes["health"]
 if err:=c.validate();err==nil{t.Fatal("unknown lane accepted")}
 delete(c.Lanes,"unexpected");delete(c.Lanes,"observations")
 if err:=c.validate();err==nil{t.Fatal("missing observation lane accepted")}
}
