package publisher

import (
 "bytes"
 "context"
 "encoding/json"
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"
)
func TestRetiredReceiptAndBoundedHandoff(t *testing.T){
 root:=filepath.Join(t.TempDir(),"retired");if e:=os.Mkdir(root,0750);e!=nil{t.Fatal(e)}
 r:=RetiredReceipt{Format:"pathfinder-receiver-ready-v1",SensorID:"sensor-a",Stream:"observations",BatchID:"batch-1",SHA256:strings.Repeat("a",64),RecordCount:3,SchemaVersion:"6",PayloadBytes:123,PreservedAt:time.Now().UTC()}
 raw,e:=json.Marshal(r);if e!=nil{t.Fatal(e)}
 key:=keyFor(r);path:=filepath.Join(root,key+".receipt.json")
 if e=os.WriteFile(path,raw,0440);e!=nil{t.Fatal(e)}
 proof,e:=ReadRetired(root,key);if e!=nil||!proof.valid||proof.receipt.BatchID!=r.BatchID{t.Fatal(proof,e)}
 if _,e=ReadRetired(root,strings.Repeat("b",64));e==nil{t.Fatal("missing receipt accepted")}
 if _,e=ReadRetired(filepath.Dir(root),key);e==nil{t.Fatal("non-retired root accepted")}
 if _,e=(Exporter{}).Window(context.Background(),proof,Request{});e==nil{t.Fatal("invalid publisher accepted")}
 dir:=t.TempDir()
 data:=[]byte("signed window")
 if e=Publish(dir,data);e!=nil{t.Fatal(e)}
 if e=Publish(dir,data);e!=nil{t.Fatal(e)}
 if e=Publish(dir,[]byte("other window"));e==nil{t.Fatal("pending window overwritten")}
 got,e:=ReadPending(dir);if e!=nil||!bytes.Equal(got,data){t.Fatal(got,e)}
 if e=os.Chmod(filepath.Join(dir,PendingName),0640);e!=nil{t.Fatal(e)}
 if _,e=ReadPending(dir);e==nil{t.Fatal("writable pending file accepted")}
}
