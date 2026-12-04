package sensoringest

import (
    "crypto/sha256"
    "encoding/hex"
    "strings"
    "bytes"
    "errors"
    "os"
    "path/filepath"
    "testing"
)

func TestReadyRawCustodyAndRecovery(t *testing.T){
    dir:=filepath.Join(t.TempDir(),"ready")
    if err:=os.Mkdir(dir,0750);err!=nil{t.Fatal(err)}
    if err:=os.Chmod(dir,0750);err!=nil{t.Fatal(err)}
    s,err:=OpenReadyCustody(dir);if err!=nil{t.Fatal(err)}
    raw:=[]byte("{\"observed_at\":\"2026-11-20T10:45:25Z\",\"schema_version\":\"5\",\"sensor_id\":\"sensor-a\",\"observed\":{},\"context\":{},\"enrichment\":{}}\n")
    b:=Batch{SensorID:"sensor-a",Stream:Observations,SchemaVersion:"5",BatchID:"batch-a",Payload:raw}
    key,err:=ReadyKey(b.SensorID,b.Stream,b.BatchID);if err!=nil{t.Fatal(err)}
    if _,_,err=ReadReady(dir,key);!errors.Is(err,os.ErrNotExist){t.Fatalf("unpublished source visible: %v",err)}
    r,err:=s.Preserve(b);if err!=nil||r.AlreadyPreserved{t.Fatalf("preserve: %+v %v",r,err)}
    receipt,body,err:=ReadReady(dir,key);if err!=nil||!bytes.Equal(body,raw)||receipt.SHA256!=r.SHA256||receipt.RecordCount!=1{t.Fatalf("read: %+v %v",receipt,err)}
    // Crash between durable receipt and READY publication: retry recovers
    // the same payload and receipt, without changing custody timestamp.
    if err=os.Remove(filepath.Join(dir,key+".ready.json"));err!=nil{t.Fatal(err)}
    if _,_,err=ReadReady(dir,key);!errors.Is(err,os.ErrNotExist){t.Fatalf("unpublished source visible: %v",err)}
    s,err=OpenReadyCustody(dir);if err!=nil{t.Fatal(err)}
    r,err=s.Preserve(b);if err!=nil||!r.AlreadyPreserved{t.Fatalf("retry: %+v %v",r,err)}
    recovered,_,err:=ReadReady(dir,key);if err!=nil||!recovered.PreservedAt.Equal(receipt.PreservedAt){t.Fatalf("receipt changed: %+v %v",recovered,err)}
    b.Payload=append(append([]byte{},raw...),raw...)
    if _,err=s.Preserve(b);!errors.Is(err,ErrBatchConflict){t.Fatalf("conflict not rejected: %v",err)}
    payload:=filepath.Join(dir,key+".ndjson")
    if err=os.Chmod(payload,0640);err!=nil{t.Fatal(err)}
    tampered:=append([]byte{},raw...);tampered[0]='['
    if err=os.WriteFile(payload,tampered,0440);err!=nil{t.Fatal(err)}
    if err=os.Chmod(payload,0440);err!=nil{t.Fatal(err)}
    if _,_,err=ReadReady(dir,key);!errors.Is(err,ErrCustodyCorrupt){t.Fatalf("tamper accepted: %v",err)}
}

func TestPinnedCustodyRejectsMismatchBeforePublication(t *testing.T){
    dir:=filepath.Join(t.TempDir(),"ready")
    if err:=os.Mkdir(dir,0750);err!=nil{t.Fatal(err)}
    if err:=os.Chmod(dir,0750);err!=nil{t.Fatal(err)}
    s,err:=OpenReadyCustody(dir);if err!=nil{t.Fatal(err)}
    raw:=[]byte("{"+stamp+`,"schema_version":"5","sensor_id":"sensor-a","observed":{},"context":{},"enrichment":{}}`+"\n")
    b:=Batch{SensorID:"sensor-a",Stream:Observations,SchemaVersion:"5",BatchID:"pinned",Payload:raw}
    sum:=sha256.Sum256(raw)
    digest:=hex.EncodeToString(sum[:])
    for _,test:=range []struct{hash string;count int}{{strings.Repeat("0",64),1},{digest,2}}{
        if _,err=s.PreservePinned(b,test.hash,test.count);!errors.Is(err,ErrInvalidBatch){t.Fatalf("invalid pin accepted: %v",err)}
        entries,e:=os.ReadDir(dir);if e!=nil||len(entries)!=0{t.Fatalf("mismatched pin created custody: %v %v",entries,e)}
    }
    r,err:=s.PreservePinned(b,digest,1)
    if err!=nil||r.SHA256!=digest||r.RecordCount!=1{t.Fatalf("valid pin: %+v %v",r,err)}
}
