package resourcewire

import(
 "context"
 "crypto/ed25519"
 "crypto/rand"
 "os"
 "path/filepath"
 "testing"
 "time"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/budget"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/hostsample"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/pressure"
)
func reading(at time.Time)hostsample.Reading{
 return hostsample.Reading{Storage:budget.Sample{At:at,ParentUsed:100,StagingUsed:10,ArtifactUsed:20,PoolFree:1000},
  Pool:hostsample.Dataset{Used:100,Available:1000},Parent:hostsample.Dataset{Used:100,Available:900,Quota:1000},
  Staging:hostsample.Dataset{Used:10,Available:90,Quota:100},Artifacts:hostsample.Dataset{Used:20,Available:180,Quota:200},Database:hostsample.Dataset{Used:30,Available:370,Quota:400},
  Pressure:pressure.Sample{At:at,CPUPercent:20,MemoryPercent:30,StoragePercent:10}}
}
func TestSignedHandoff(t *testing.T){
 pub,key,e:=ed25519.GenerateKey(rand.Reader);if e!=nil{t.Fatal(e)}
 at:=time.Now();v:=reading(at);data,e:=Sign("c220-optic",v,key);if e!=nil{t.Fatal(e)}
 dir:=t.TempDir();if e=Publish(dir,data);e!=nil{t.Fatal(e)}
 reader:=Reader{dir,"c220-optic",pub,time.Minute};got,e:=reader.Read(context.Background());if e!=nil||!got.Storage.At.Equal(at)||got.Storage.PoolFree!=1000{t.Fatal(got,e)}
 if _,e=Verify(data,"other",pub,at,time.Minute);e==nil{t.Fatal("cross-scope sample")}
 if _,e=Verify(data,"c220-optic",pub,at.Add(2*time.Minute),time.Minute);e==nil{t.Fatal("stale sample")}
 if _,e=Verify(data,"c220-optic",pub,at.Add(-time.Second),time.Minute);e==nil{t.Fatal("future sample")}
 bad:=append([]byte(nil),data...);bad[len(bad)/2]^=1
 if _,e=Verify(bad,"c220-optic",pub,at,time.Minute);e==nil{t.Fatal("tampered sample")}
 other,_,e:=ed25519.GenerateKey(rand.Reader);if e!=nil{t.Fatal(e)}
 if _,e=Verify(data,"c220-optic",other,at,time.Minute);e==nil{t.Fatal("wrong key")}
 v.Storage.StagingUsed=99;if _,e=Sign("c220-optic",v,key);e==nil{t.Fatal("inconsistent sample")}
 if e=os.Chmod(filepath.Join(dir,"sample.json"),0644);e!=nil{t.Fatal(e)}
 if _,e=reader.Read(context.Background());e==nil{t.Fatal("writable file accepted")}
}

func TestAccountingAvailability(t *testing.T){
 _,key,e:=ed25519.GenerateKey(rand.Reader);if e!=nil{t.Fatal(e)}
 v:=reading(time.Now());v.JailCPU=10
 if _,e=Sign("test",v,key);e==nil{t.Fatal("fabricated unavailable measurement")}
 v.JailAccounting=true
 if _,e=Sign("test",v,key);e!=nil{t.Fatal(e)}
 v.JailCPU=99
 if _,e=Sign("test",v,key);e==nil{t.Fatal("jail pressure omitted")}
}
