//go:build linux || freebsd || darwin

package sender
import(
 "bytes"
 "context"
 "io"
 "os"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
 "path/filepath"
 "testing"
 "time"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/decode"
 protocol "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationprotocol"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
 v7 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv7"
)
func TestCandidateNativeLocalCustody(t *testing.T){
 root,err:=filepath.EvalSymlinks(t.TempDir());if err!=nil{t.Fatal(err)}
 spool,err:=OpenReleaseSpool(filepath.Join(root,"release"),"Gateway","observations","7",4<<20);if err!=nil{t.Fatal(err)}
 c:=ActiveConfig{Root:filepath.Join(root,"active"),MaxBytes:1<<20,MaxRecords:3,RolloverInterval:time.Minute,SyncInterval:time.Second,ManagedReceipts:true,LinkReleases:true,RecordTimeOnly:true}
 w,err:=OpenActiveWriter(c,spool);if err!=nil{t.Fatal(err)}
 s,err:=NewProducerStore(w);if err!=nil{t.Fatal(err)}
 if _,err=s.Write([]byte("{}\n"));err==nil{t.Fatal("arbitrary candidate bytes admitted")}
 r:=v6.Record{SchemaVersion:"6",Kind:"other_l2",SensorID:"Gateway"}
 if _,err=s.WriteNativeObservation(&r,time.Now(),nil);err==nil{t.Fatal("V6 admitted into V7 lane")}
 var records []v6.Record
 var controls []*protocol.ControlEvidence
 var times []time.Time
 want:=map[string]bool{}
 for i:=0;i<8;i++{
  frame:=[]byte{1,0x80,0xc2,0,0,0x0e,2,0,0,0,0,1,0x81,0,0,byte(i),0x88,0xcc,0,0}
  r,x,ok:=decode.FrameWithProtocols(frame);if !ok{t.Fatal("frame rejected")}
  r.SensorID="Gateway";r.Interface="eth0";r.InterfaceIndex=2;r.TimestampSource="kernel_software_ns"
  control:=protocol.ControlFromFrame(x);at:=time.Unix(1796500000,int64(i+1)).UTC()
  records=append(records,r);controls=append(controls,control);times=append(times,at)
  oracle:=r;raw,err:=v7.AppendNativeControl(nil,&oracle,control,at);if err!=nil{t.Fatal(err)}
  want[string(raw)]=true
 }
 _,n,d,err:=s.WriteNativeV7Observations(records,controls,times,nil,4096)
 if err!=nil||n!=8||d!=0{t.Fatal(n,d,err)}
 if err=w.Close();err!=nil{t.Fatal(err)}
 // Reopen the same bound lane, not a freshly relabeled V6 lane.
 w,err=OpenActiveWriter(c,spool);if err!=nil{t.Fatal(err)}
 if err=w.Close();err!=nil{t.Fatal(err)}
 keys,_,err:=spool.keysAndUsed();if err!=nil||len(keys)!=3{t.Fatal(keys,err)}
 for _,key:=range keys{
  rel,raw,err:=spool.load(key);if err!=nil||rel.SchemaVersion!="7"{t.Fatal(rel,err)}
  for _,line:=range bytes.Split(raw[:len(raw)-1],[]byte{'\n'}){
   if !want[string(line)]{t.Fatal("changed or duplicate record")}
   delete(want,string(line))
  }
 }
 if len(want)!=0{t.Fatal("missing released evidence",len(want))}
 poolRoot:=filepath.Join(root,"pool")
 p,err:=OpenVersionedContainerPool(poolRoot,64<<20,8<<20,nil,"Gateway","7")
 if err!=nil{t.Fatal(err)}
 if n,e:=spool.HandoffContainer(context.Background(),poolRoot,8<<20,10,p);e!=nil||n!=3{t.Fatal(n,e)}
 pending,err:=p.PendingContainers();if err!=nil||len(pending)!=1{t.Fatal(pending,err)}
 container:=pending[0]
 if err=p.Close();err!=nil{t.Fatal(err)}
 if old,e:=OpenContainerPool(poolRoot,64<<20,8<<20,nil,"Gateway");e==nil{old.Close();t.Fatal("V6 pool adopted V7 custody")}
 p,err=OpenVersionedContainerPool(poolRoot,64<<20,8<<20,nil,"Gateway","7");if err!=nil{t.Fatal(err)}
 defer p.Close()
 f,err:=container.Open();if err!=nil{t.Fatal(err)}
 plan,err:=bulk.ReadManifest(f,8<<20);if err!=nil||plan.ID!=container.Plan.ID||plan.Records!=8{f.Close();t.Fatal(plan,err)}
 err=bulk.ReadMembers(f,plan,func(d bulk.Descriptor,b []byte)error{
  if d.SchemaVersion!="7"{t.Fatal("schema changed")}
  raw,e:=bulk.DecodeMember(d,b);if e!=nil{return e}
  for _,line:=range bytes.Split(raw[:len(raw)-1],[]byte{'\\n'}){
   if _,e=v7.DecodeVerifiedResolved(line,"Gateway");e!=nil{return e}
  }
  return nil
 });if err!=nil{f.Close();t.Fatal(err)}
 if _,err=io.Copy(io.Discard,f);err!=nil{f.Close();t.Fatal(err)}
 if err=f.Close();err!=nil{t.Fatal(err)}
 bad:=containerTestResponse(container);bad.Receipts[0].RecordCount++
 if err=p.Settle(container,bad);err==nil{t.Fatal("incorrect receipt accepted")}
 if _,err=os.Stat(container.Path);err!=nil{t.Fatal("unacknowledged container lost",err)}
 if err=p.Settle(container,containerTestResponse(container));err!=nil{t.Fatal(err)}
 if _,err=os.Stat(container.Path);!os.IsNotExist(err){t.Fatal("settled container remains",err)}
}
