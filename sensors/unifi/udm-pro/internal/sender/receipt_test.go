package sender
import(
 "encoding/json"
 "strings"
 "testing"
)
func TestReceiptRequiresExactExplicitMembers(t *testing.T){
 r:=response{Status:"preserved",Receipt:Receipt{SensorID:"Gateway",Stream:"observations",BatchID:"one",SHA256:digest([]byte("{}\n")),RecordCount:1}}
 raw,err:=json.Marshal(r);if err!=nil{t.Fatal(err)}
 good:=string(raw)
 got,err:=decodeReceipt(raw);if err!=nil||got!=r{t.Fatal(got,err)}
 for _,bad:=range []string{
  strings.Replace(good,`,"indexed":false`,"",1),
  strings.Replace(good,`,"already_preserved":false`,"",1),
  strings.Replace(good,`"indexed":false`,`"indexed":null`,1),
  strings.Replace(good,`"already_preserved":false`,`"already_preserved":null`,1),
  strings.Replace(good,`"indexed":false`,`"indexed":true,"indexed":false`,1),
  strings.Replace(good,`"record_count":1`,`"record_count":2,"record_count":1`,1),
  strings.Replace(good,`"indexed":false`,`"INDEXED":false`,1),
  strings.Replace(good,`"indexed":false`,`"indexed":false,"extra":1`,1),
  good+"{}",
 }{if _,err=decodeReceipt([]byte(bad));err==nil{t.Fatalf("ambiguous receipt accepted: %s",bad)}}
}
