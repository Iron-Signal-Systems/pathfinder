package sensorsor
import("encoding/json";"strings";"testing")
func TestRelationalConntrackIdentity(t *testing.T){
 e:=NewRelationalNative()
 raw:=strings.Replace(records["conntrack"],"\"id\":42","\"id\":42,\"unreplied\":true",1)
 raw=strings.Replace(raw,"\"source_port\":50000","\"source_port\":50000,\"protocol_number\":6,\"icmp_id\":65535,\"icmp_code\":9,\"icmp_type\":8",1)
 raw=strings.Replace(raw,"\"packets\":10","\"packets\":18446744073709551615",1)
 if err:=e.AppendValidatedNative("conntrack",ctx,1,[]byte(raw),"sensor-a");err!=nil{t.Fatal(err)}
 if err:=e.AppendValidatedNative("identity",ctx,2,[]byte(records["identity"]),"sensor-a");err!=nil{t.Fatal(err)}
 for name,table:=range e.Tables{for _,c:=range table.Names{if relationalRawColumn(c){t.Fatal(name,c)}};for _,row:=range table.NativeRows{for _,v:=range row{if _,ok:=v.(json.RawMessage);ok{t.Fatal("JSON cell",name)}}}}
 get:=func(table,col string)any{t.Helper();r:=e.Tables[table];for i,n:=range r.Names{if n==col{return r.NativeRows[0][i]}};t.Fatal("missing",col);return nil}
 if get("sensor_conntrack_event","unreplied")!=true||get("sensor_conntrack_event","original_icmp_id")!=65535||get("sensor_conntrack_event","original_packets")!=uint64(18446744073709551615){t.Fatal("conntrack source facts lost")}
 if get("sensor_identity_endpoint","lease_expires_nanosecond")!=0{t.Fatal("lease precision lost")}
}
