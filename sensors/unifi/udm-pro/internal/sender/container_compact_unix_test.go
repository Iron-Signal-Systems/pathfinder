//go:build linux || freebsd || darwin

package sender

import(
 "context"
 "errors"
 "os"
 "path/filepath"
 "testing"
 "time"
)

func TestAggregateReceiptReplayFence(t *testing.T){
 base:=t.TempDir()
 s,err:=OpenReleaseSpool(filepath.Join(base,"release"),"Gateway","observations","6",1<<20);if err!=nil{t.Fatal(err)}
 c:=ActiveConfig{Root:filepath.Join(base,"active"),MaxBytes:16,MaxRecords:2,RolloverInterval:time.Minute,SyncInterval:time.Second,ManagedReceipts:true}
 root:=filepath.Join(base,"pool")
 p,err:=OpenContainerPool(root,64<<20,8<<20,nil,"Gateway");if err!=nil{t.Fatal(err)}
 defer p.Close()
 w,err:=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
 raw:=[]byte("{}\n")
 if _,err=w.Write(raw);err!=nil{t.Fatal(err)}
 id:=w.Stats().BatchID
 if err=w.sealLocked();err!=nil{t.Fatal(err)}
 if _,err=s.publishRelease(id,raw,true);err!=nil{t.Fatal(err)}
 if n,err:=s.HandoffContainer(context.Background(),root,8<<20,8,p);err!=nil||n!=1{t.Fatal(n,err)}
 pending,err:=p.PendingContainers();if err!=nil||len(pending)!=1{t.Fatal(pending,err)}
 container:=pending[0]
 if err=p.Settle(container,containerTestResponse(container));err!=nil{t.Fatal(err)}
 if n,err:=p.CompactContainerReceipts(context.Background(),8,s);err!=nil||n!=0{t.Fatal("active replay fence",n,err)}
 w.lock.Close()
 w,err=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
 if err=w.Maintain(time.Now());err!=nil{t.Fatal(err)}
 if n,err:=p.CompactContainerReceipts(context.Background(),8,s);err!=nil||n!=0{t.Fatal("release replay fence",n,err)}
 if n,err:=s.HandoffContainer(context.Background(),root,8<<20,8,p);err!=nil||n!=1{t.Fatal(n,err)}
 if n,err:=p.CompactContainerReceipts(context.Background(),8,s);err!=nil||n!=1{t.Fatal("closed source ACK retained",n,err)}
 if _,err=os.Stat(p.ackPath(container.Plan.ID));!errors.Is(err,os.ErrNotExist){t.Fatal(err)}
 if p.used!=0||len(p.acknowledged)!=0||len(p.acks)!=0{t.Fatal("accounting or index not reclaimed")}
 if _,err=s.Publish(id,raw);!errors.Is(err,ErrConflict){t.Fatal("replay accepted",err)}
 if err=w.Close();err!=nil{t.Fatal(err)}
}

func TestAggregateReceiptWithoutOriginRetained(t *testing.T){
 base:=t.TempDir()
 s,err:=OpenReleaseSpool(filepath.Join(base,"release"),"Gateway","observations","6",1<<20);if err!=nil{t.Fatal(err)}
 p,err:=OpenContainerPool(filepath.Join(base,"pool"),64<<20,8<<20,nil,"Gateway");if err!=nil{t.Fatal(err)}
 defer p.Close()
 if _,err=s.Publish("legacy",[]byte("{}\n"));err!=nil{t.Fatal(err)}
 if n,err:=s.HandoffContainer(context.Background(),p.root,8<<20,8,p);err!=nil||n!=1{t.Fatal(n,err)}
 pending,err:=p.PendingContainers();if err!=nil||len(pending)!=1{t.Fatal(pending,err)}
 if err=p.Settle(pending[0],containerTestResponse(pending[0]));err!=nil{t.Fatal(err)}
 if n,err:=p.CompactContainerReceipts(context.Background(),8,s);err!=nil||n!=0{t.Fatal(n,err)}
 if _,err=os.Stat(p.ackPath(pending[0].Plan.ID));err!=nil{t.Fatal(err)}
}
