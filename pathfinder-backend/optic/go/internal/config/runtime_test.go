package config

import(
 "bytes"
 "crypto/ed25519"
 "crypto/rand"
 "encoding/hex"
 "encoding/json"
 "strings"
 "testing"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/source"
)
func TestRuntimeDecode(t *testing.T){
 f,e:=Decode(strings.NewReader(valid));if e!=nil{t.Fatal(e)}
 key,_,e:=ed25519.GenerateKey(rand.Reader);if e!=nil{t.Fatal(e)}
 c:=Runtime{Version:1,SocketDir:"/run/optic-pg",SocketPort:5432,Scope:"fixture-optic",PublicKeyHex:hex.EncodeToString(key),SampleDir:"/run/optic-sample",LockDir:"/data/optic/lock",ReceiptDir:"/data/optic/receipts",StagingDir:"/data/optic/staging",ArtifactDir:"/data/optic/artifacts",ZstdPath:"/usr/local/bin/zstd",ZstdLevel:3,StoredLimitBytes:1<<30,OverheadBytes:1<<20,SampleIntervalSeconds:5,SampleTimeoutSeconds:3,SampleMaxAgeSeconds:20,RecoveryTimeoutSeconds:600,JournalTimeoutSeconds:30,OperationTimeoutSeconds:120,CPUHighPercent:75,CPUCriticalPercent:90,MemoryHighPercent:75,MemoryCriticalPercent:90,RecoverySamples:2,MaxReceiptEntries:4096,ProcessingMaxJobRecords:100000,ProcessingMaxJobMiB:256,ProcessingReserveMiB:2048,ProcessingRetrySeconds:300,ProcessingMaxAttempts:3,Collections:[]source.Collection{}}
 data,e:=json.Marshal(c);if e!=nil{t.Fatal(e)}
 got,e:=DecodeRuntime(bytes.NewReader(data),f,nil);if e!=nil||got.Engine(f).Pressure.MaxWorkers!=4{t.Fatal(got,e)}
 for _,s:=range []string{
 strings.Replace(string(data),`"version":1`,`"version":1,"version":1`,1),
 strings.Replace(string(data),`"version":1`,`"version":1,"dsn":"remote"`,1),
 strings.Replace(string(data),`"version":1`,`"version":1,"projection":{"authority":"retired"}`,1),
 strings.Replace(string(data),`"collections":[]`,`"collections":null`,1),
 strings.Replace(string(data),`"/data/optic/receipts"`,`"/data/optic/lock"`,1),
 strings.Replace(string(data),`"sample_max_age_seconds":20`,`"sample_max_age_seconds":1`,1),
 }{if _,e=DecodeRuntime(strings.NewReader(s),f,nil);e==nil{t.Fatal("invalid runtime configuration accepted")}}
 c.Collections=[]source.Collection{{Provider:"fixture",Key:"one",Adapter:"fixture",Enabled:true,Endpoint:"https://example.org/feed",PolicyRef:"fixture",CommercialUse:source.Allowed,Redistribution:source.Unknown,ScheduleSeconds:60,TimeoutSeconds:30,RetrySeconds:10,MaxBytes:100,MaxExpandedBytes:100}}
 data,e=json.Marshal(c);if e!=nil{t.Fatal(e)}
 if _,e=DecodeRuntime(bytes.NewReader(data),f,nil);e==nil{t.Fatal("enabled uncompiled provider accepted")}
 c.Collections[0].Enabled=false;data,e=json.Marshal(c);if e!=nil{t.Fatal(e)}
 if _,e=DecodeRuntime(bytes.NewReader(data),f,nil);e!=nil{t.Fatal("disabled candidate rejected",e)}
}
