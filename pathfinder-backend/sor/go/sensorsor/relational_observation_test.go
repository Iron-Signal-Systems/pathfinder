package sensorsor

import (
 "testing"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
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

func TestRelationalV6LiteralTextAndNull(t *testing.T){
 for _,o:=range v6ProjectionFixtures(t){
  o.Observed.DNS.QueryName=`\N`
  o.Observed.DNS.QueryType="no_record"
  raw,err:=v6.Encode(o);if err!=nil{t.Fatal(err)}
  e:=NewRelationalNative()
  ctx:=Context{SensorUUID:"00000000-0000-4000-8000-000000000001",BatchUUID:"00000000-0000-4000-8000-000000000002",StartOrdinal:1}
  if err=e.AppendV6Native(ctx,1,raw,o.SensorID);err!=nil{t.Fatal(err)}
  table:=e.Tables["sensor_observation"]
  for i,col:=range table.Names{
   if col=="dns_query_name"&&table.NativeRows[0][i]!=`\N`{t.Fatal("literal text lost")}
   if col=="dns_query_type"&&table.NativeRows[0][i]!=nil{t.Fatal("missing typed NULL")}
  }
 }
}
