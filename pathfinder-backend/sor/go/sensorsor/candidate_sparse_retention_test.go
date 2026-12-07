package sensorsor
import("reflect";"testing";"time")
func TestSparseControlDemand(t *testing.T){
 c:="sensor_observation_control"
 l:="sensor_observation_lldp"
 tlv:=l+"_tlvs"
 m:="sensor_observation_dhcp_v6"
 o:=m+"_option"
 for _,tc:=range []struct{in,want []string}{
  {nil,[]string{}},{[]string{tlv,tlv},[]string{c,l,tlv}},
  {[]string{m},[]string{c,m,o}},{[]string{o},[]string{c,m,o}},
 }{
  got,err:=CandidateControlDemand(tc.in);if err!=nil||!reflect.DeepEqual(got,tc.want){t.Fatal(got,err)}
 }
 if _,err:=CandidateControlDemand([]string{"sensor_observation_fake"});err==nil{t.Fatal("unknown accepted")}
 got,err:=CandidateControlMissing([]string{c,l},[]string{l,c},[]string{tlv});if err!=nil||!reflect.DeepEqual(got,[]string{tlv}){t.Fatal(got,err)}
 if _,err=CandidateControlMissing([]string{c,l},[]string{c},nil);err==nil{t.Fatal("missing declared member accepted")}
 if _,err=CandidateControlMissing(nil,[]string{c},nil);err==nil{t.Fatal("untracked member accepted")}
}
func TestSparseControlWindowDays(t *testing.T){
 e:=NewRelationalNative()
 name:="sensor_observation_vlan_tag"
 midnight:=time.Date(2026,12,7,0,0,0,0,time.UTC)
 e.Tables[name]=&Columns{Table:name,Names:candidateControlSchema[name],NativeRows:[][]any{
  {midnight.Add(-time.Nanosecond),"id",0,0x8100,1},
  {midnight.Add(-time.Microsecond),"id2",0,0x8100,1},
 }}
 got,err:=CandidateControlWindowDemand(e)
 if err!=nil||len(got)!=2{t.Fatal(got,err)}
 for _,d:=range []time.Time{midnight,midnight.AddDate(0,0,-1)}{
  if !reflect.DeepEqual(got[d],[]string{"sensor_observation_control",name}){t.Fatal(got)}
 }
}
