package sensoringest

import(
 "bytes"
 "context"
 "errors"
 "fmt"
 "io"
 "os"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
 v7 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv7"
)

// readyStreamWriter validates complete individual records as decoded bytes
// arrive. Only an incomplete line is retained across chunks. The exact
// input chunk (not reconstructed JSON) is written once to private custody.
type readyStreamWriter struct{
 ctx context.Context
 dst io.Writer
 batch Batch
 allowV6 bool
 allowV7 bool
 validatorV7 v7.Validator
 tail []byte
 count int
 first,last time.Time
 diskErr error
}
func(w *readyStreamWriter) validate(line []byte)error{
 // Preserve the existing ScanLines CRLF interpretation. The original
 // bytes remain unchanged, and relational admission still checks framing.
 if len(line)>0&&line[len(line)-1]=='\r'{line=line[:len(line)-1]}
 if len(line)==0||len(line)>MaxRecordBytes||w.count>=bulk.MaxMemberRecords{return ErrInvalidBatch}
 var record Record
 var err error
 if w.allowV7&&w.batch.Stream==Observations&&w.batch.SchemaVersion=="7"{
  record,err=validateV7With(&w.validatorV7,line,w.batch.SensorID)
 }else if w.allowV6&&w.batch.Stream==Observations&&w.batch.SchemaVersion=="6"{
  record,err=ValidateV6Observation(line,w.batch.SensorID)
 }else{record,err=Validate(w.batch.Stream,line,w.batch.SensorID)}
 if err!=nil{return fmt.Errorf("batch record %d: %w",w.count+1,err)}
 if record.SchemaVersion!=w.batch.SchemaVersion||record.ObservedAt.IsZero(){return ErrInvalidBatch}
 at:=record.ObservedAt.UTC()
 if w.count==0||at.Before(w.first){w.first=at}
 if w.count==0||at.After(w.last){w.last=at}
 w.count++
 return nil
}
func(w *readyStreamWriter) Write(chunk []byte)(int,error){
 if err:=w.ctx.Err();err!=nil{return 0,err}
 rest:=chunk
 for len(rest)>0{
  line,remaining,found:=bytes.Cut(rest,[]byte{'\n'})
  if len(line)>MaxRecordBytes+1-len(w.tail){return 0,ErrInvalidBatch}
  if !found{w.tail=append(w.tail,line...);break}
  if len(w.tail)>0{
   w.tail=append(w.tail,line...)
   if err:=w.validate(w.tail);err!=nil{return 0,err}
   w.tail=w.tail[:0]
  }else if err:=w.validate(line);err!=nil{return 0,err}
  rest=remaining
 }
 n,err:=w.dst.Write(chunk)
 if err==nil&&n!=len(chunk){err=io.ErrShortWrite}
 if err!=nil{w.diskErr=err}
 return n,err
}

// prepareReadyStream never links a payload before encoded and decoded
// lengths, both digests, gzip integrity, framing, count and source
// schema have been proven. A failure removes only its own private temp.
func(s *ReadyCustody) prepareReadyStream(ctx context.Context,d bulk.Descriptor,encoded io.Reader)(pendingReady,error){
 return s.prepareReadyStreamProfile(ctx,d,encoded,false)
}
func(s *ReadyCustody) prepareReadyStreamProfile(ctx context.Context,d bulk.Descriptor,encoded io.Reader,wireless bool)(pendingReady,error){
 var zero pendingReady
 if ctx==nil||encoded==nil||d.PayloadBytes<1||d.PayloadBytes>bulk.MaxMemberBytes||d.RecordCount<1||d.RecordCount>bulk.MaxMemberRecords||(!s.allowV6&&(d.PayloadBytes>MaxBatchBytes||d.RecordCount>MaxBatchRecords)){return zero,ErrInvalidBatch}
 if wireless!=bulk.IsWirelessStream(d.Stream)||wireless&&d.SchemaVersion!="1"{return zero,ErrUnsupported}
 batch:=Batch{SensorID:d.SensorID,Stream:Stream(d.Stream),SchemaVersion:d.SchemaVersion,BatchID:d.BatchID}
 key,err:=ReadyKey(batch.SensorID,batch.Stream,batch.BatchID);if err!=nil{return zero,err}
 f,err:=os.CreateTemp(s.directory,".pending-ready-");if err!=nil{return zero,err}
 defer os.Remove(f.Name())
 defer f.Close()
 w:=&readyStreamWriter{ctx:ctx,dst:f,batch:batch,allowV6:s.allowV6,allowV7:s.allowV7}
 var sink io.Writer=w
 var proof *wirelessLineProof
 if wireless{proof=&wirelessLineProof{ctx:ctx,stream:d.Stream,sensor:d.SensorID};sink=io.MultiWriter(proof,f)}
 if err=bulk.DecodeMemberTo(d,encoded,sink);err!=nil{
  if w.diskErr!=nil{return zero,w.diskErr}
  if ctx.Err()!=nil{return zero,ctx.Err()}
  return zero,fmt.Errorf("%w: bulk stream: %w",ErrInvalidBatch,err)
 }
 if wireless{
  if len(proof.tail)!=0||proof.summary.Records!=int64(d.RecordCount){return zero,ErrInvalidBatch}
  w.count=d.RecordCount;w.first=proof.summary.FirstObservedAt();w.last=proof.summary.LastObservedAt()
 }
 if len(w.tail)!=0||w.count!=d.RecordCount{return zero,ErrInvalidBatch}
 if err=ctx.Err();err!=nil{return zero,err}
 r:=ReadyReceipt{Format:ReadyFormat,CustodyReceipt:CustodyReceipt{SensorID:d.SensorID,Stream:batch.Stream,BatchID:d.BatchID,SHA256:d.PayloadSHA256,RecordCount:d.RecordCount},SchemaVersion:d.SchemaVersion,PayloadBytes:d.PayloadBytes,PreservedAt:time.Now().UTC(),FirstObservedAt:w.first,LastObservedAt:w.last}
 return s.finishReady(key,r,func(payload string)(bool,error){
  if err=f.Chmod(0440);err!=nil{return false,err}
  if err=f.Sync();err!=nil{return false,err}
  if err=os.Link(f.Name(),payload);err==nil{return true,nil}
  if !errors.Is(err,os.ErrExist){return false,err}
  if err=compareReadyStream(payload,f,int64(d.PayloadBytes));err!=nil{return false,err}
  return false,nil
 })
}

// On replay or a competing exact publisher, compare immutable bytes in
// fixed chunks. Never trust the filename, receipt or claimed digest alone.
func compareReadyStream(path string,source *os.File,size int64)error{
 before,err:=os.Lstat(path);if err!=nil{return err}
 if !before.Mode().IsRegular()||before.Mode().Perm()!=0440||before.Size()!=size{return ErrBatchConflict}
 prior,err:=os.Open(path);if err!=nil{return err}
 defer prior.Close()
 info,err:=prior.Stat();if err!=nil{return err}
 if !os.SameFile(before,info)||info.Size()!=size||!info.ModTime().Equal(before.ModTime()){return ErrCustodyCorrupt}
 if _,err=source.Seek(0,io.SeekStart);err!=nil{return err}
 var a,b [64<<10]byte
 remaining:=size
 for remaining>0{
  n:=int64(len(a));if remaining<n{n=remaining}
  if _,err=io.ReadFull(source,a[:int(n)]);err!=nil{return err}
  if _,err=io.ReadFull(prior,b[:int(n)]);err!=nil{return ErrCustodyCorrupt}
  if !bytes.Equal(a[:int(n)],b[:int(n)]){return ErrBatchConflict}
  remaining-=n
 }
 after,err:=prior.Stat();if err!=nil{return err}
 current,err:=os.Lstat(path);if err!=nil{return err}
 if !os.SameFile(before,after)||!os.SameFile(before,current)||after.Size()!=size||current.Size()!=size||!after.ModTime().Equal(before.ModTime())||!current.ModTime().Equal(before.ModTime()){return ErrCustodyCorrupt}
 return nil
}
