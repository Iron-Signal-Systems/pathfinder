package main
import "testing"
func TestExperimentalObservationOutputGate(t *testing.T){
 for _,v:=range []struct{schema,dir string;ok bool}{{"5","",true},{"5","/old",true},{"6","",true},{"6","/old",false},{"7","",false}}{
  if (validateObservationOutput(v.schema,v.dir)==nil)!=v.ok{t.Fatal(v)}
 }
}
