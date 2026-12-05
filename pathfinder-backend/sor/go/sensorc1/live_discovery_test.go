package sensorc1

import(
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
)
func TestLiveDiscoveryHintsAndReconciliation(t *testing.T){
 dir:=t.TempDir()
 path:=filepath.Join(dir,sensoringest.ReadyHintFilename)
 first:=strings.Repeat("a",64)
 second:=strings.Repeat("b",64)
 if err:=os.WriteFile(path,[]byte(first+"\n"),0640);err!=nil{t.Fatal(err)}
 if err:=os.Chmod(path,0640);err!=nil{t.Fatal(err)}
 now:=time.Unix(1000,0)
 d:=liveDiscovery{}
 if keys,full:=d.next(dir,now);!full||len(keys)!=0||d.offset!=65{t.Fatal(keys,full,d)}
 if keys,full:=d.next(dir,now.Add(time.Second));full||len(keys)!=0{t.Fatal("idle scan repeated",keys,full)}
 f,err:=os.OpenFile(path,os.O_APPEND|os.O_WRONLY,0);if err!=nil{t.Fatal(err)}
 if _,err=f.WriteString(second+"\n");err!=nil{t.Fatal(err)}
 if err=f.Close();err!=nil{t.Fatal(err)}
 if keys,full:=d.next(dir,now.Add(2*time.Second));full||len(keys)!=1||keys[0]!=second{t.Fatal(keys,full)}
 d.deferred=true
 if _,full:=d.next(dir,now.Add(3*time.Second));!full{t.Fatal("B deferred original not reconsidered")}
 d.deferred=false
 if _,full:=d.next(dir,now.Add(18*time.Second));!full{t.Fatal("periodic reconciliation missing")}
 if err=os.Remove(path);err!=nil{t.Fatal(err)}
 if _,full:=d.next(dir,now.Add(19*time.Second));!full{t.Fatal("missing hints suppressed reconciliation")}
}
