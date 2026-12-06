package sensoringest

import (
 "bytes"
 "errors"
 "os"
 "path/filepath"
 "testing"
)

func TestExpiredDispositionRetirement(t *testing.T){
 parent:=t.TempDir()
 ready,broot:=filepath.Join(parent,"ready"),filepath.Join(parent,"b")
 for _,p:=range []string{ready,broot}{if e:=os.Mkdir(p,0750);e!=nil{t.Fatal(e)}}
 open:=func()*ReadyCustody{s,e:=OpenReadyCustodyV6(ready);if e!=nil{t.Fatal(e)};if e=s.EnableSoRRetirement(broot);e!=nil{t.Fatal(e)};return s}
 s:=open()
 b:=Batch{SensorID:"test",Stream:Identity,SchemaVersion:"1",BatchID:"expired-disposition",Payload:[]byte(`{"observed_at":"2026-12-05T10:45:25Z","schema_version":"1","record_type":"endpoint_identity_snapshot","endpoints":[]}`+"\n")}
 if _,e:=s.Preserve(b);e!=nil{t.Fatal(e)}
 key,e:=ReadyKey(b.SensorID,b.Stream,b.BatchID);if e!=nil{t.Fatal(e)}
 r,e:=ReadReadyReceipt(ready,key);if e!=nil{t.Fatal(e)}
 normal,e:=VerificationProof(r);if e!=nil{t.Fatal(e)}
 expired,e:=ExpirationProof(r);if e!=nil{t.Fatal(e)}
 if bytes.Equal(normal,expired){t.Fatal("proof domains overlap")}
 if ok,e:=s.RetireVerified(key,expired);e==nil||ok{t.Fatal("expiration proof accepted as relational proof",ok,e)}
 if e=PublishExpirationProof(broot,key,r);e!=nil{t.Fatal(e)}
 if e=PublishVerificationProof(broot,key,r);e!=nil{t.Fatal(e)}
 if _,e=s.ReapVerified(broot);e==nil{t.Fatal("contradictory B proofs accepted")}
 if e=os.Remove(filepath.Join(broot,key+VerifiedSuffix));e!=nil{t.Fatal(e)}
 if n,e:=s.ReapVerified(broot);e!=nil||n!=1{t.Fatal(n,e)}
 if ok,e:=RetiredComplete(ready,key);e!=nil||!ok{t.Fatal(ok,e)}
 if ok,e:=ReadExpiredDisposition(ready,key,r);e!=nil||!ok{t.Fatal(ok,e)}
 if _,e=os.Stat(filepath.Join(ready,key+".ndjson"));!errors.Is(e,os.ErrNotExist){t.Fatal("expired payload retained",e)}
 if ok,e:=s.RetireVerified(key,normal);e==nil||ok{t.Fatal("expired disposition rewritten as acceptance",ok,e)}
 s=open()
 if n,e:=s.ReapVerified(broot);e!=nil||n!=0{t.Fatal(n,e)}
 if got,e:=s.Preserve(b);e!=nil||!got.AlreadyPreserved{t.Fatal(got,e)}
}
