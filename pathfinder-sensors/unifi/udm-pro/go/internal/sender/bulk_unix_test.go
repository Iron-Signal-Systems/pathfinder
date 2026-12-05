//go:build linux || freebsd || darwin

package sender

import(
 "context"
 "bytes"
 "errors"
 "io"
 "os"
 "path/filepath"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
)

type bulkTestTransport struct{calls int; fail bool}
func(t *bulkTestTransport) Deliver(context.Context,Descriptor,[]byte)(Receipt,error){return Receipt{},errors.New("unexpected single delivery")}
func(t *bulkTestTransport) DeliverBulk(ctx context.Context,p bulk.Plan,open func(bulk.Descriptor)(io.ReadCloser,error))(bulk.Response,error){
 t.calls++
 if t.fail{return bulk.Response{},errors.New("offline")}
 if _,err:=bulk.Write(io.Discard,p.Manifest,bulk.MaxWireBytes,open);err!=nil{return bulk.Response{},err}
 r:=bulk.Response{Status:"preserved",ManifestSHA256:p.ID}
 for _,d:=range p.Manifest.Members{r.Receipts=append(r.Receipts,bulk.Receipt{SensorID:d.SensorID,Stream:d.Stream,BatchID:d.BatchID,SHA256:d.PayloadSHA256,RecordCount:d.RecordCount})}
 return r,nil
}
func TestBulkDeliveryPreservesAndSettlesOriginals(t *testing.T){
 p,err:=OpenPool(filepath.Join(t.TempDir(),"pool"),32<<20);if err!=nil{t.Fatal(err)}
 defer p.Close()
 for _,id:=range []string{"one","two","three"}{
  d,b,e:=Seal("Gateway","observations","6",id,[]byte("{}\n"));if e!=nil{t.Fatal(e)}
  if _,e=p.Stage(d,b);e!=nil{t.Fatal(e)}
 }
 ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
 transport:=&bulkTestTransport{}
 n:=0
 c:=DeliveryConfig{BulkBytes:8<<20,Workers:1,PollInterval:time.Millisecond,RetryBackoff:time.Millisecond,TransferTimeout:time.Second,Report:func(e DeliveryEvent){if e.Err!=nil{t.Error(e.Err)}else{n++;if n==3{cancel()}}}}
 if err=p.RunDelivery(ctx,c,transport);err!=nil{t.Fatal(err)}
 pending,err:=p.Pending();if err!=nil||len(pending)!=0||n!=3||transport.calls!=1{t.Fatal(len(pending),n,transport.calls,err)}
}
func TestBulkDeliveryEndpointBackoff(t *testing.T){
 p,err:=OpenPool(filepath.Join(t.TempDir(),"pool"),32<<20);if err!=nil{t.Fatal(err)}
 defer p.Close()
 for _,id:=range []string{"one","two","three"}{
  d,b,e:=Seal("Gateway","observations","6",id,[]byte("{}\n"));if e!=nil{t.Fatal(e)}
  if _,e=p.Stage(d,b);e!=nil{t.Fatal(e)}
 }
 ctx,cancel:=context.WithTimeout(context.Background(),50*time.Millisecond);defer cancel()
 transport:=&bulkTestTransport{fail:true}
 c:=DeliveryConfig{BulkBytes:8<<20,Workers:1,PollInterval:time.Millisecond,RetryBackoff:time.Second,TransferTimeout:time.Second}
 if err=p.RunDelivery(ctx,c,transport);err!=nil{t.Fatal(err)}
 pending,err:=p.Pending();if err!=nil||len(pending)!=3||transport.calls!=1{t.Fatal(len(pending),transport.calls,err)}
}
func TestGroupSettlementRejectsMismatchedReceipt(t *testing.T){
 p,err:=OpenPool(filepath.Join(t.TempDir(),"pool"),32<<20);if err!=nil{t.Fatal(err)}
 defer p.Close()
 d,b,err:=Seal("Gateway","observations","6","one",[]byte("{}\n"));if err!=nil{t.Fatal(err)}
 if _,err=p.Stage(d,b);err!=nil{t.Fatal(err)}
 r:=Receipt{SensorID:d.SensorID,Stream:d.Stream,BatchID:d.BatchID,SHA256:d.PayloadSHA256,RecordCount:d.RecordCount+1}
 if err=p.settleGroup([]Descriptor{d},[]Receipt{r});!errors.Is(err,ErrReceipt){t.Fatal(err)}
 if _,err=os.Stat(p.path(batchKey(d),".batch"));err!=nil{t.Fatal(err)}
 if _,err=os.Stat(p.path(batchKey(d),".ack"));!errors.Is(err,os.ErrNotExist){t.Fatal(err)}
}

func TestBulkDirectReadDetectsPayloadCorruption(t *testing.T){
 p,err:=OpenPool(filepath.Join(t.TempDir(),"pool"),32<<20);if err!=nil{t.Fatal(err)}
 defer p.Close()
 d,b,err:=Seal("Gateway","observations","6","corrupt",bytes.Repeat([]byte("{}\n"),100));if err!=nil{t.Fatal(err)}
 if _,err=p.Stage(d,b);err!=nil{t.Fatal(err)}
 f,err:=os.OpenFile(p.path(batchKey(d),".batch"),os.O_WRONLY,0);if err!=nil{t.Fatal(err)}
 info,err:=f.Stat();if err!=nil{f.Close();t.Fatal(err)}
 if _,err=f.WriteAt([]byte{b[len(b)-1]^1},info.Size()-1);err!=nil{f.Close();t.Fatal(err)}
 if err=f.Close();err!=nil{t.Fatal(err)}
 manifest:=bulk.Manifest{Members:[]bulk.Descriptor{bulk.Descriptor(d)}}
 if _,err=bulk.Write(io.Discard,manifest,bulk.MaxWireBytes,p.openBulkMember);err==nil{t.Fatal("changed encoded bytes accepted")}
 if _,err=os.Stat(p.path(batchKey(d),".batch"));err!=nil{t.Fatal("pending evidence removed",err)}
 if _,err=os.Stat(p.path(batchKey(d),".ack"));!errors.Is(err,os.ErrNotExist){t.Fatal("unexpected ACK",err)}
}

type cancelBulkTransport struct{ entered chan struct{} }
func(t *cancelBulkTransport) Deliver(context.Context,Descriptor,[]byte)(Receipt,error){return Receipt{},errors.New("unexpected single delivery")}
func(t *cancelBulkTransport) DeliverBulk(ctx context.Context,p bulk.Plan,open func(bulk.Descriptor)(io.ReadCloser,error))(bulk.Response,error){
 close(t.entered)
 <-ctx.Done()
 return bulk.Response{},ctx.Err()
}
func TestBulkCancellationRetainsPending(t *testing.T){
 p,err:=OpenPool(filepath.Join(t.TempDir(),"pool"),32<<20);if err!=nil{t.Fatal(err)}
 defer p.Close()
 d,b,err:=Seal("Gateway","observations","6","cancel",[]byte("{}\n"));if err!=nil{t.Fatal(err)}
 if _,err=p.Stage(d,b);err!=nil{t.Fatal(err)}
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 tpt:=&cancelBulkTransport{entered:make(chan struct{})}
 done:=make(chan error,1)
 go func(){done<-p.RunDelivery(ctx,DeliveryConfig{BulkBytes:8<<20,Workers:1,PollInterval:time.Millisecond,RetryBackoff:time.Second,TransferTimeout:time.Minute},tpt)}()
 select{case <-tpt.entered:case <-time.After(2*time.Second):t.Fatal("delivery not entered")}
 cancel()
 select{case err=<-done:if err!=nil{t.Fatal(err)};case <-time.After(2*time.Second):t.Fatal("shutdown blocked on transfer deadline")}
 pending,err:=p.Pending();if err!=nil||len(pending)!=1||pending[0]!=d{t.Fatal(pending,err)}
}
