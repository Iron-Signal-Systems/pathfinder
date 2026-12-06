package observationprotocol
import("bytes";"encoding/json";"reflect";"testing")
func TestPlainControlRosterParity(t *testing.T){
 var v ControlEvidence;fillControlValue(reflect.ValueOf(&v).Elem(),0)
 // Existing full fixture includes escaped strings; use plain ASCII values
 // throughout, preserving all pointers and populated collections.
 var sanitize func(reflect.Value)
 sanitize=func(x reflect.Value){
  switch x.Kind(){
  case reflect.Pointer:if !x.IsNil(){sanitize(x.Elem())}
  case reflect.Struct:for i:=0;i<x.NumField();i++{sanitize(x.Field(i))}
  case reflect.Slice:for i:=0;i<x.Len();i++{sanitize(x.Index(i))}
  case reflect.String:if x.Len()>0{x.SetString("plain")}
  }
 }
 sanitize(reflect.ValueOf(&v).Elem())
 for _,x:=range []ControlEvidence{{},v,{VLANs:[]VLANTag{{TPID:0x8100,TCI:0}}}}{
  raw,err:=json.Marshal(x);if err!=nil{t.Fatal(err)}
  r,n,ok:=DecodePlainControl(raw);if !ok||n!=len(raw){t.Fatalf("plain control missed %s",raw)}
  got,err:=json.Marshal(r);if err!=nil||!bytes.Equal(got,raw){t.Fatal(string(got),string(raw),err)}
 }
}
