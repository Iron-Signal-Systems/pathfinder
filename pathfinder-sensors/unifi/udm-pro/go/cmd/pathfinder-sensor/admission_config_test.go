package main
import "testing"
func TestManagedAdmissionPolicy(t *testing.T){
 for _,v:=range []struct{wait,retry int64;valid bool}{{0,0,true},{0,1,false},{1,0,false},{100,10,true},{100,101,false},{30001,1,false},{-1,1,false}}{
  if got:=validAdmissionPolicy(managedLaneConfig{AdmissionWaitMS:v.wait,AdmissionRetryMS:v.retry});got!=v.valid{t.Fatal(v,got)}
 }
}
