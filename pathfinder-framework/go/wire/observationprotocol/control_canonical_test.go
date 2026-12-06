package observationprotocol
import("bytes";"encoding/json";"reflect";"testing")

// Populate every field, including optional pointers, nested lists and
// recursive types up to a bounded depth. The standard JSON encoder is an
// independent field-roster and canonical escaping oracle.
func fillControlValue(v reflect.Value,depth int){
 if depth>7{return}
 switch v.Kind(){
 case reflect.Struct:for i:=0;i<v.NumField();i++{fillControlValue(v.Field(i),depth+1)}
 case reflect.Pointer:v.Set(reflect.New(v.Type().Elem()));fillControlValue(v.Elem(),depth+1)
 case reflect.Slice:v.Set(reflect.MakeSlice(v.Type(),2,2));for i:=0;i<2;i++{fillControlValue(v.Index(i),depth+1)}
 case reflect.String:v.SetString("a<&>\\\"\n\t\u2028"+string([]byte{0xff}))
 case reflect.Bool:v.SetBool(true)
 case reflect.Uint8,reflect.Uint16,reflect.Uint32,reflect.Uint64:v.SetUint(7)
 }
}
func TestControlCanonicalRoster(t *testing.T){
 var filled ControlEvidence;fillControlValue(reflect.ValueOf(&filled).Elem(),0)
 zero:=uint16(0)
 for _,v:=range []ControlEvidence{{},filled,{LLDP:&LLDP{TLVs:[]LLDPTLV{{TTLSeconds:&zero}}}},{DHCPv4:&DHCPv4{Options:[]DHCPv4Option{}}},{DHCPv4:&DHCPv4{}}}{
  want,err:=json.Marshal(v);if err!=nil{t.Fatal(err)}
  got:=AppendControlCanonical([]byte("prefix"),v)
  if !bytes.Equal(got[6:],want){t.Fatalf("want %s\ngot %s",want,got[6:])}
 }
}
func TestControlSparseOrdinary(t *testing.T){
 if ControlFromFrame(FrameProtocols{State:Complete})!=nil{t.Fatal("ordinary packet gets redundant extension")}
 r:=ControlFromFrame(FrameProtocols{State:Complete,VLANs:[]VLANTag{{TPID:0x8100,TCI:0}}})
 if r==nil||len(r.VLANs)!=1||r.FrameState!=""{t.Fatal(r)}
}
