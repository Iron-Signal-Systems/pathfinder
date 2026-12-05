package sensorsor
import("testing";"strings";"encoding/json")
func TestRelationalHealth(t *testing.T){
 e:=NewRelationalNative()
 raw:=strings.Replace(records["health"],"\"observations_written\":5000","\"observations_written\":18446744073709551615,\"interfaces\":[{\"interface\":\"br0\",\"kernel_drops\":42}]",1)
 raw=strings.Replace(raw,"\"identity\":{}","\"identity\":{\"snapshots_written\":5}",1)
 raw=strings.Replace(raw,"\"storage\":{}}","\"storage\":{\"stats\":{\"active_bytes\":123}},\"producer_lifecycle\":[{\"stream\":\"observations\",\"state\":\"running\",\"since\":\"2026-11-20T09:00:00.123456789Z\",\"pressure_retries\":8}]}",1)
 if err:=e.AppendValidatedNative("health",ctx,1,[]byte(raw),"sensor-a");err!=nil{t.Fatal(err)}
 get:=func(table,col string)any{t.Helper();r:=e.Tables[table];if r==nil{t.Fatal("missing",table)};for i,n:=range r.Names{if n==col{return r.NativeRows[0][i]}};t.Fatal("missing",col);return nil}
 if get("sensor_health","observations_written")!=uint64(18446744073709551615)||get("sensor_health_interface","kernel_drops")!=uint64(42)||get("sensor_health_storage","active_bytes")!=uint64(123)||get("sensor_health_lifecycle","since_nanosecond")!=123456789{t.Fatal("lost typed health facts")}
 for name,table:=range e.Tables{for _,c:=range table.Names{if relationalRawColumn(c){t.Fatal(name,c)}};for _,row:=range table.NativeRows{for _,v:=range row{if _,ok:=v.(json.RawMessage);ok{t.Fatal("JSON cell",name)}}}}
 if err:=NewRelationalNative().AppendValidatedNative("health",ctx,1,[]byte(strings.Replace(raw,"\"kernel_drops\":42","\"unknown_counter\":42",1)),"sensor-a");err==nil{t.Fatal("unknown evidence admitted")}
}
