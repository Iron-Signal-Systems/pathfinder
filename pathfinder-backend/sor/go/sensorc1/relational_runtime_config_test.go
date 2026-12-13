package sensorc1
import("strings";"testing")
func TestParseRetainedStageConfig(t *testing.T){
 raw:=`{"side":"a","role":"pf_retained_a","ready_dir":"/mnt/pathfinder-retained-ready","state_dir":"/var/db/pathfinder-retained/a","b_proof_dir":"/mnt/pathfinder-retained-b","c_completion_dir":"/mnt/pathfinder-retained-c","socket":"/tmp","contract_sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","sensors":[{"key":"fixture","uuid":"00000000-0000-0000-0000-000000000001"}],"min_workers":1,"max_workers":4,"poll":"5s","projection_records":4096,"projection_bytes":8388608,"wireless_records":1024,"reclaim_limit":128,"reclaim_timeout":"45s"}`
 o,e:=ParseRetainedStageConfig([]byte(raw),"a",CloneWriteAuthorization);if e!=nil||o.Live.Side!="a"||o.Live.Role!="pf_retained_a"||o.MaxRecords!=4096{t.Fatal(o,e)}
 for _,bad:=range []string{strings.Replace(raw,"pf_retained_a","pf_retained_b",1),strings.Replace(raw,"\"min_workers\":1,","",1),strings.Replace(raw,"\"min_workers\":1","\"min_workers\":1,\"min_workers\":2",1),strings.Replace(raw,"\"key\":\"fixture\"","\"key\":\"fixture\",\"key\":\"other\"",1),strings.Replace(raw,"\"/mnt/pathfinder-retained-b\"","\"/mnt/pathfinder-retained-ready\"",1),raw+"{}",strings.Replace(raw,"\"projection_records\"","\"unknown\"",1)}{if _,e=ParseRetainedStageConfig([]byte(bad),"a",CloneWriteAuthorization);e==nil{t.Fatal("invalid config accepted",bad)}}
 larger:=strings.Replace(strings.Replace(raw,"\"projection_records\":4096","\"projection_records\":16384",1),"\"projection_bytes\":8388608","\"projection_bytes\":33554432",1)
 if n,e:=ParseRetainedStageConfig([]byte(larger),"a",CloneWriteAuthorization);e!=nil||n.MaxRecords!=16384||n.MaxBytes!=33554432{t.Fatal("bounded larger projection",n,e)}
 for _,bad:=range []string{strings.Replace(larger,"16384","16385",1),strings.Replace(larger,"33554432","33554433",1)}{if _,e=ParseRetainedStageConfig([]byte(bad),"a",CloneWriteAuthorization);e==nil{t.Fatal("unbounded projection accepted")}}
 if o.SlotMode{t.Fatal("legacy config activated slots")}
 native:=strings.Replace(raw,`"side":"a"`,`"side":"a","slot_mode":true`,1)
 if n,e:=ParseRetainedStageConfig([]byte(native),"a",CloneWriteAuthorization);e!=nil||!n.SlotMode{t.Fatal("explicit slot mode",n,e)}
 if _,e=ParseRetainedStageConfig([]byte(raw),"b",CloneWriteAuthorization);e==nil{t.Fatal("wrong service side")}
 reclaim:=strings.Replace(strings.Replace(raw,`"side":"a"`,`"side":"reclaim"`,1),"pf_retained_a","pf_retained_reclaim",1)
 if r,e:=ParseRetainedStageConfig([]byte(reclaim),"reclaim",CloneWriteAuthorization);e!=nil||r.Live.MaxWorkers!=4{t.Fatal("adaptive reclaim bounds",r,e)}
}
