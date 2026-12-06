package sensorc1

import(
 "testing"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
)
func TestLocalSegmentVersion(t *testing.T){
 for _,c:=range []struct{s sensoringest.Stream;declared,want string}{
  {sensoringest.Observations,"","5"},{sensoringest.Observations,"5","5"},{sensoringest.Observations,"6","6"},
  {sensoringest.Conntrack,"","1"},{sensoringest.Health,"2","2"},{sensoringest.Identity,"","1"},
  {sensoringest.Conntrack,"6",""},{sensoringest.Observations,"7",""},
 }{
  got,err:=localSegmentVersion(c.s,c.declared)
  if got!=c.want||(err!=nil)!=(c.want==""){t.Fatal(c,got,err)}
 }
}
