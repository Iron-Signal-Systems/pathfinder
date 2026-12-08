package sensoringest
import("bytes";"context";"os";"path/filepath";"testing")
func TestWirelessIsolatedRetirement(t *testing.T){
 root,proof:=t.TempDir(),t.TempDir()
 for _,d:=range []string{root,proof}{if e:=os.Chmod(d,0750);e!=nil{t.Fatal(e)}}
 s,e:=OpenWirelessCandidateCustody(root);if e!=nil{t.Fatal(e)}
 d,raw:=wirelessDescriptor(t,"wifi",wirelessRaw(t,wirelessWiFi()),true)
 if _,e=s.PreserveWirelessCandidate(context.Background(),d,bytes.NewReader(raw));e!=nil{t.Fatal(e)}
 key,e:=ReadyKey(d.SensorID,Stream(d.Stream),d.BatchID);if e!=nil{t.Fatal(e)}
 r,e:=ReadReadyReceipt(root,key);if e!=nil{t.Fatal(e)}
 if n,e:=s.ReapVerified(proof);e!=nil||n!=0{t.Fatal(n,e)}
 if e=PublishWirelessCandidateVerificationProof(proof,key,r);e!=nil{t.Fatal(e)}
 if n,e:=s.ReapVerified(proof);e!=nil||n!=1{t.Fatal(n,e)}
 if ok,e:=RetiredComplete(root,key);e!=nil||!ok{t.Fatal(ok,e)}
 if _,e=os.Stat(filepath.Join(root,key+".ndjson"));!os.IsNotExist(e){t.Fatal("original not reclaimed",e)}
 if _,e=OpenReadyCustodyV7(root);e==nil{t.Fatal("ordinary receiver adopted isolated root")}
 s,e=OpenWirelessCandidateCustody(root);if e!=nil{t.Fatal(e)}
 if got,e:=s.PreserveWirelessCandidate(context.Background(),d,bytes.NewReader(raw));e!=nil||!got.AlreadyPreserved{t.Fatal(got,e)}
}
