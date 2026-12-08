package sensoringest

import (
 "bytes"
 "context"
 "errors"
 "os"
 "path/filepath"
 "testing"
)
func TestWirelessCandidateReadyReplay(t *testing.T){
 root:=t.TempDir();if e:=os.Chmod(root,0750);e!=nil{t.Fatal(e)}
 s,e:=OpenReadyCustodyV7(root);if e!=nil{t.Fatal(e)}
 r:=wirelessWiFi();raw:=wirelessRaw(t,r)
 d,encoded:=wirelessDescriptor(t,"wifi",raw,true)
 receipt,e:=s.preserveWirelessCandidate(context.Background(),d,bytes.NewReader(encoded));if e!=nil||receipt.AlreadyPreserved{t.Fatal(receipt,e)}
 key,e:=ReadyKey(d.SensorID,Stream(d.Stream),d.BatchID);if e!=nil{t.Fatal(e)}
 got,e:=VisitReadyRecords(context.Background(),root,key,func(_ ReadyReceipt,n int,line []byte)error{
  if n!=1||!bytes.Equal(line,raw[:len(raw)-1]){t.Fatal("source changed")};return nil
 });if e!=nil||got.FirstObservedAt.UnixNano()!=20||got.LastObservedAt.UnixNano()!=30{t.Fatal(got,e)}
 // Reopen and replay exactly the same original. No new record or copy.
 s,e=OpenReadyCustodyV7(root);if e!=nil{t.Fatal(e)}
 receipt,e=s.preserveWirelessCandidate(context.Background(),d,bytes.NewReader(encoded));if e!=nil||!receipt.AlreadyPreserved{t.Fatal(receipt,e)}
 r.Count++;other:=wirelessRaw(t,r);d2,p2:=wirelessDescriptor(t,"wifi",other,true)
 if _,e=s.preserveWirelessCandidate(context.Background(),d2,bytes.NewReader(p2));!errors.Is(e,ErrBatchConflict){t.Fatal("conflicting replay",e)}
 bad:=append([]byte{},encoded...);bad[len(bad)-1]^=1
 if _,e=s.preserveWirelessCandidate(context.Background(),d,bytes.NewReader(bad));e==nil{t.Fatal("corrupt original accepted")}
 if e=PublishVerificationProof(root,key,got);!errors.Is(e,ErrUnsupported){t.Fatal("wireless proof published prematurely",e)}
 if _,e=os.Stat(filepath.Join(root,key+".ndjson"));e!=nil{t.Fatal("original lost",e)}
}
