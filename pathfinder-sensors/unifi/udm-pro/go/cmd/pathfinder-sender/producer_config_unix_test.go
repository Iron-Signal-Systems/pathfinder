//go:build linux || freebsd || darwin

package main

import(
 "encoding/json"
 "os"
 "path/filepath"
 "testing"
)
func TestProducerSenderSharedConfigAgreement(t *testing.T){
 c:=Config{SensorID:"Gateway",Root:"/data/pathfinder-managed/custody",MinFreeBytes:1<<30,SettlementReserveBytes:16<<20,ReleaseBytes:map[string]int64{}}
 lanes:=map[string]map[string]int64{}
 for _,stream:=range streams{c.ReleaseBytes[stream]=1<<20;lanes[stream]=map[string]int64{"release_bytes":1<<20}}
 path:=filepath.Join(t.TempDir(),"producer.json")
 data:=map[string]any{"sensor_id":c.SensorID,"root":c.Root,"min_free_bytes":c.MinFreeBytes,"settlement_reserve_bytes":c.SettlementReserveBytes,"lanes":lanes}
 write:=func(){t.Helper();b,err:=json.Marshal(data);if err!=nil{t.Fatal(err)};if err=os.WriteFile(path,b,0600);err!=nil{t.Fatal(err)}}
 write();if err:=verifyProducerConfig(c,path);err!=nil{t.Fatal(err)}
 data["observation_schema"]="7";write();if err:=verifyProducerConfig(c,path);err==nil{t.Fatal("V7 network sender allowed")}
 c.ObservationSchema="7";if err:=verifyProducerConfig(c,path);err!=nil{t.Fatal(err)}
 c.ObservationSchema="6";data["observation_schema"]="6";write();if err:=verifyProducerConfig(c,path);err!=nil{t.Fatal(err)}
 lanes["health"]["release_bytes"]++
 write();if err:=verifyProducerConfig(c,path);err==nil{t.Fatal("divergent release limit accepted")}
 lanes["health"]["release_bytes"]--
 data["root"]="/legacy"
 write();if err:=verifyProducerConfig(c,path);err==nil{t.Fatal("divergent root accepted")}
}

func TestProducerSenderPassiveLaneAgreement(t *testing.T){
 c:=Config{SensorID:"pi-zero2",Root:"/var/lib/pathfinder-managed",MinFreeBytes:1<<30,SettlementReserveBytes:16<<20,ReleaseBytes:map[string]int64{"observations":1<<20,"health":1<<20}}
 lanes:=map[string]map[string]int64{"observations":{"release_bytes":1<<20},"health":{"release_bytes":1<<20}}
 path:=filepath.Join(t.TempDir(),"producer.json")
 data:=map[string]any{"sensor_id":c.SensorID,"root":c.Root,"min_free_bytes":c.MinFreeBytes,"settlement_reserve_bytes":c.SettlementReserveBytes,"lanes":lanes}
 write:=func(){t.Helper();b,err:=json.Marshal(data);if err!=nil{t.Fatal(err)};if err=os.WriteFile(path,b,0600);err!=nil{t.Fatal(err)}}
 write();if err:=verifyProducerConfig(c,path);err!=nil{t.Fatal(err)}
 delete(lanes,"health");lanes["identity"]=map[string]int64{"release_bytes":1<<20}
 write();if err:=verifyProducerConfig(c,path);err==nil{t.Fatal("different lane set accepted")}
}
