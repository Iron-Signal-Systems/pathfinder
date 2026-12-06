package publisher

import(
 "context"
 "encoding/json"
 "errors"
 "io"
 "os"
 "path/filepath"
 "strings"
 "syscall"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/projection"
)

// Discovery retains a directory iterator across bounded passes. Reopening
// after EOF or restart rescans older entries: filesystem listing order and
// observation time are never treated as a committed acceptance watermark.
type Discovery struct{Root string; entries *os.File}
func(d *Discovery)Close()error{if d.entries==nil{return nil};e:=d.entries.Close();d.entries=nil;return e}
func(d *Discovery)Next(limit int,visit func(string)(bool,error))(string,error){
 if limit<1||limit>4096||visit==nil||filepath.Base(d.Root)!="retired"{return "",errors.New("invalid discovery bounds")}
 if d.entries==nil{
  if e:=safeDir(d.Root);e!=nil{return "",e}
  f,e:=os.Open(d.Root);if e!=nil{return "",e};d.entries=f
 }
 for i:=0;i<limit;i++{
  rows,e:=d.entries.ReadDir(1)
  if errors.Is(e,io.EOF){return "",d.Close()}
  if e!=nil{return "",e}
  if len(rows)!=1{return "",errors.New("unexpected discovery result")}
  name:=rows[0].Name()
  if !strings.HasSuffix(name,".receipt.json"){continue}
  key:=strings.TrimSuffix(name,".receipt.json")
  if !digestRE.MatchString(key){return "",errors.New("invalid retired receipt filename")}
  yes,e:=visit(key);if e!=nil{return "",e};if yes{return key,nil}
 }
 return "",nil
}
const activeName="active.batch"
type activeBatch struct{Key string; StartSequence int64; StartSHA256 string}
type Delivery struct{
 Supervisor Supervisor
 Discovery *Discovery
 AckDir,CompletedDir string
 MaxRecords,ScanLimit int
 // MaxSequence bounds total acknowledged windows and therefore completed receipts.
 MaxSequence int64
 Export func(context.Context,Proof,Request)([]byte,error)
}
func(d Delivery)lock(fn func()error)error{
 if e:=safeDir(d.Supervisor.Dir);e!=nil{return e}
 f,e:=os.OpenFile(filepath.Join(d.Supervisor.Dir,"delivery.lock"),os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW,0600);if e!=nil{return e};defer f.Close()
 st,e:=f.Stat();if e!=nil||!st.Mode().IsRegular()||st.Mode().Perm()!=0600{return errors.New("unsafe delivery lock")}
 if e=syscall.Flock(int(f.Fd()),syscall.LOCK_EX|syscall.LOCK_NB);e!=nil{return e}
 defer syscall.Flock(int(f.Fd()),syscall.LOCK_UN)
 return fn()
}
func(d Delivery)completed(key string)(bool,error){
 raw,e:=readSmall(filepath.Join(d.CompletedDir,key),0600,maxStateBytes)
 if errors.Is(e,os.ErrNotExist){return false,nil};if e!=nil{return false,e}
 var c Checkpoint
 if e=json.Unmarshal(raw,&c);e!=nil{return false,e}
 initial,e:=d.Supervisor.initial();if e!=nil{return false,e}
 if c.Authority!=initial.Authority||c.Scope!=initial.Scope||c.Epoch!=initial.Epoch||c.PublisherKeySHA256!=initial.PublisherKeySHA256||c.AckKeySHA256!=initial.AckKeySHA256||c.Cursor.Sequence<1||!digestRE.MatchString(c.Cursor.SHA256)||c.BatchRecords<1||c.AcceptedOrdinal!=c.BatchRecords{return false,errors.New("invalid completed batch checkpoint")}
 return true,nil
}
// Step is single-owner and bounded. It never waits for OPTIC. A missing
// acknowledgment leaves the pending file and source coverage intact.
// Errors are reported to the exporter supervisor, not the SoR/C1 writer.
func(d Delivery)Step(ctx context.Context)(state string,err error){
 if d.Discovery==nil||d.Export==nil||d.MaxRecords<1||d.MaxRecords>projection.MaxRecords||d.ScanLimit<1||d.ScanLimit>4096||d.MaxSequence<1{return "",errors.New("invalid delivery bounds")}
 for _,dir:=range []string{d.AckDir,d.CompletedDir,d.Discovery.Root}{if e:=safeDir(dir);e!=nil{return "",e}}
 dirs:=[]string{d.Supervisor.Dir,d.AckDir,d.CompletedDir,d.Discovery.Root}
 for i,a:=range dirs{for _,b:=range dirs[:i]{if a==b||strings.HasPrefix(a,b+"/")||strings.HasPrefix(b,a+"/"){return "",errors.New("delivery roots must be disjoint")}}}
 err=d.lock(func()error{
  if e:=ctx.Err();e!=nil{return e}
  c,e:=d.Supervisor.Load();if e!=nil{return e}
  activePath:=filepath.Join(d.Supervisor.Dir,activeName)
  var a activeBatch
  raw,e:=readSmall(activePath,0600,1024)
  if e==nil{
   if e=json.Unmarshal(raw,&a);e!=nil{return e}
   if !digestRE.MatchString(a.Key)||a.StartSequence<0||a.StartSequence>c.Cursor.Sequence||!digestRE.MatchString(a.StartSHA256)||a.StartSequence==c.Cursor.Sequence&&a.StartSHA256!=c.Cursor.SHA256{return errors.New("active batch checkpoint conflict")}
  }else if !errors.Is(e,os.ErrNotExist){return e}
  pending,e:=ReadPending(d.Supervisor.Dir)
  if e==nil{
   if a.Key==""{return errors.New("pending projection has no active source")}
   v,e:=projection.Verify(pending,d.Supervisor.Binding);if e!=nil{return e}
   ack,e:=ReadAck(d.AckDir);if errors.Is(e,os.ErrNotExist){state="AWAITING_ACK";return nil};if e!=nil{return e}
   // A valid old ack is normal while the new window is in flight. Do
   // not advance for any nonmatching ack; a future or corrupt ack fails.
   if e=projection.VerifyAck(ack,d.Supervisor.AckKey,v);e!=nil{
    state="AWAITING_EXACT_ACK";return nil
   }
   if e=d.Supervisor.Acknowledge(ack);e!=nil{return e}
   state="ACKNOWLEDGED";return nil
  }else if !errors.Is(e,os.ErrNotExist){return e}
  if a.Key!=""&&c.Cursor.Sequence>a.StartSequence&&c.AcceptedOrdinal==c.BatchRecords{
   // After an acknowledged final window, finish the durable per-source
   // receipt before removing active selection. Repeat safely on restart.
   done,e:=d.completed(a.Key);if e!=nil{return e}
   if !done{raw,e:=json.Marshal(c);if e!=nil{return e};if e=replaceSmall(d.CompletedDir,a.Key,0600,raw);e!=nil{return e}}
   if e=syncDir(d.CompletedDir);e!=nil{return e}
   if e=os.Remove(activePath);e!=nil{return e};if e=syncDir(d.Supervisor.Dir);e!=nil{return e}
   state="BATCH_COMPLETE";return nil
  }
  if a.Key==""{
   if c.Cursor.Sequence>0&&c.AcceptedOrdinal!=c.BatchRecords{return errors.New("incomplete batch has no active source")}
   if c.Cursor.Sequence>=d.MaxSequence{return errors.New("publisher metadata sequence budget reached")}
   key,e:=d.Discovery.Next(d.ScanLimit,func(key string)(bool,error){
    done,e:=d.completed(key);if e!=nil||done{return false,e}
    // Other receiver streams are valid receipts, but outside this
    // projection profile. Inspect only their bounded immutable metadata.
    raw,e:=readSmall(filepath.Join(d.Discovery.Root,key+".receipt.json"),0440,64<<10);if e!=nil{return false,e}
    var r RetiredReceipt
    if e=json.Unmarshal(raw,&r);e!=nil{return false,e}
    if keyFor(r)!=key||r.Format!="pathfinder-receiver-ready-v1"{return false,errors.New("retired receipt identity conflict")}
    return r.Stream=="observations"&&supportedSchema(r.SchemaVersion),nil
   });if e!=nil{return e}
   if key==""{state="DISCOVERY_IDLE";return nil}
   a=activeBatch{key,c.Cursor.Sequence,c.Cursor.SHA256}
   raw,e:=json.Marshal(a);if e!=nil{return e}
   if e=replaceSmall(d.Supervisor.Dir,activeName,0600,raw);e!=nil{return e}
  }
  proof,e:=ReadRetired(d.Discovery.Root,a.Key);if e!=nil{return e}
  first:=int64(1)
  if c.Cursor.Sequence>a.StartSequence{first=c.AcceptedOrdinal+1}
  if c.Cursor.Sequence>=d.MaxSequence{return errors.New("publisher metadata sequence budget reached")}
  if c.Cursor.Sequence==int64(1<<63-1){return errors.New("publisher sequence exhausted")}
  raw,e=d.Export(ctx,proof,Request{Authority:c.Authority,Scope:c.Scope,Epoch:c.Epoch,Sequence:c.Cursor.Sequence+1,PreviousSHA256:c.Cursor.SHA256,FirstOrdinal:first,MaxRecords:d.MaxRecords})
  if e!=nil{return e}
  if e=d.Supervisor.Stage(raw);e!=nil{return e}
  state="STAGED";return nil
 })
 return
}
