package sensorsor

import (
 "testing"
 v6 "github.com/Iron-Signal-Systems/pathfinder/wire/observationv6"
)
func TestRelationalObservationExtras(t *testing.T){
 for _,o:=range v6ProjectionFixtures(t){
  o.Observed.Network.DSCP=42
  o.Observed.Ethernet.VLANPriority=5
  raw,err:=v6.Encode(o);if err!=nil{t.Fatal(err)}
  r,err:=v6.DecodeResolved(raw,o.SensorID);if err!=nil{t.Fatal(err)}
  cells,err:=NewNative().relationalObservationExtras(r,0,0);if err!=nil{t.Fatal(err)}
  idx:=map[string]int{};for i,c:=range relationalObservationColumns{idx[c]=i}
  if cells[idx["ip_dscp"]]!=42||cells[idx["ethernet_vlan_priority"]]!=5{t.Fatal("missing typed metadata")}
 }
}
