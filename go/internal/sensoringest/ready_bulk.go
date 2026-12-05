package sensoringest

import(
 "context"
 "io"
 "fmt"
 "sync"
 "github.com/Iron-Signal-Systems/pathfinder/wire/bulk"
)

// BulkMemberAdmission is shared across every envelope and individual
// receiver request. Slots cover decode, validation and durable preparation;
// publication remains ordered within each envelope.
type BulkMemberAdmission interface{
 AcquireBulkMember(context.Context)error
 ReleaseBulkMember(preparedBytes int64)
}

// PreserveBulk retains the serial direct-call contract.
func(s *ReadyCustody) PreserveBulk(ctx context.Context,r io.Reader,p bulk.Plan)([]CustodyReceipt,error){
 return s.preserveBulk(ctx,r,p,nil)
}

// PreserveBulkScheduled streams one member at a time into a globally
// bounded admission budget. At most one encoded member waits per envelope;
// at most the configured worker count holds active decoded payloads.
// No aggregate receipt is returned for a partial or invalid envelope.
func(s *ReadyCustody) PreserveBulkScheduled(ctx context.Context,r io.Reader,p bulk.Plan,a BulkMemberAdmission)([]CustodyReceipt,error){
 if a==nil{return nil,ErrInvalidBatch}
 return s.preserveBulk(ctx,r,p,a)
}
func(s *ReadyCustody) preserveBulk(ctx context.Context,r io.Reader,p bulk.Plan,a BulkMemberAdmission)([]CustodyReceipt,error){
 if s==nil||ctx==nil{return nil,ErrInvalidBatch}
 s.retireMu.RLock();defer s.retireMu.RUnlock()
 ctx,cancel:=context.WithCancel(ctx)
 defer cancel()
 const groupSize=64
 var group [groupSize]pendingReady
 n:=0
 var wg sync.WaitGroup
 var once sync.Once
 var failure error
 fail:=func(e error){once.Do(func(){failure=e;cancel()})}
 // Join admitted work on every exit, including truncated framing, canceled
 // requests and conflicts. No goroutine outlives the envelope.
 defer wg.Wait()
 receipts:=make([]CustodyReceipt,0,len(p.Manifest.Members))
 flush:=func()error{
  wg.Wait()
  if failure!=nil{return failure}
  if err:=ctx.Err();err!=nil{return err}
  got,err:=s.publishReadyGroup(group[:n])
  if err!=nil{return err}
  receipts=append(receipts,got...)
  for i:=0;i<n;i++{group[i]=pendingReady{}}
  n=0
  return nil
 }
 prepare:=func(d bulk.Descriptor,encoded []byte,slot *pendingReady)error{
  if err:=ctx.Err();err!=nil{return err}
  // Frame decoding checks the encoded hash and size; prepareReady
  // checks the original SHA256 and validates/counts every record.
  // Neither hash nor count is accepted from the manifest alone.
  raw,err:=bulk.DecodeMemberPayload(d,encoded)
  if err!=nil{return fmt.Errorf("%w: bulk member decoding",ErrInvalidBatch)}
  pending,err:=s.prepareReady(Batch{SensorID:d.SensorID,Stream:Stream(d.Stream),SchemaVersion:d.SchemaVersion,BatchID:d.BatchID,Payload:raw},d.PayloadSHA256,d.RecordCount)
  if err!=nil{return err}
  *slot=pending
  return nil
 }
 err:=bulk.ReadMemberFrames(r,p,func(d bulk.Descriptor,encoded []byte)error{
  if err:=ctx.Err();err!=nil{return err}
  slot:=&group[n]
  n++
  if a==nil{
   if err:=prepare(d,encoded,slot);err!=nil{return err}
  }else{
   if err:=a.AcquireBulkMember(ctx);err!=nil{return err}
   wg.Add(1)
   go func(){
    defer wg.Done()
    var prepared int64
    defer func(){a.ReleaseBulkMember(prepared)}()
    if e:=prepare(d,encoded,slot);e!=nil{fail(e);return}
    prepared=int64(d.PayloadBytes)
   }()
  }
  if n==groupSize{return flush()}
  return nil
 })
 if err!=nil{
  cancel()
  wg.Wait()
  if failure!=nil{return nil,failure}
  return nil,err
 }
 if err=flush();err!=nil{return nil,err}
 if len(receipts)!=len(p.Manifest.Members){return nil,ErrCustodyCorrupt}
 return receipts,nil
}
