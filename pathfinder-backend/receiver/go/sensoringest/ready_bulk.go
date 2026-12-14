package sensoringest

import(
 "context"
 "io"
 "bytes"
 "sync"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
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
// bounded admission budget. Small encoded members are allocated only after
// admission; decoded evidence streams into private temporary custody.
// No aggregate receipt is returned for a partial or invalid envelope.
func(s *ReadyCustody) PreserveBulkScheduled(ctx context.Context,r io.Reader,p bulk.Plan,a BulkMemberAdmission)([]CustodyReceipt,error){
 if a==nil{return nil,ErrInvalidBatch}
 return s.preserveBulk(ctx,r,p,a)
}
func(s *ReadyCustody) preserveBulk(ctx context.Context,r io.Reader,p bulk.Plan,a BulkMemberAdmission)([]CustodyReceipt,error){
 if s==nil||ctx==nil{return nil,ErrInvalidBatch}
 if s.wirelessCandidate{return nil,ErrUnsupported}
 // Direct callers must not bypass the HTTP manifest admission fence.
 s.retireMu.RLock();defer s.retireMu.RUnlock()
 for _,d:=range p.Manifest.Members{
  if bulk.IsWirelessStream(d.Stream)&&!s.WirelessAdmissionEnabled(){return nil,ErrUnsupported}
  if s.correlation!=nil&&d.Stream==string(Observations)&&d.SchemaVersion!="7"{return nil,ErrUnsupported}
 }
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
 prepare:=func(d bulk.Descriptor,encoded io.Reader,slot *pendingReady)error{
  if err:=ctx.Err();err!=nil{return err}
  pending,err:=s.prepareReadyStreamProfile(ctx,d,encoded,bulk.IsWirelessStream(d.Stream))
  if err!=nil{return err}
  *slot=pending
  return nil
 }
 // Small frames can be handed to independent workers. A future larger
 // member streams directly from the bounded HTTP reader under a slot;
 // it is never allocated as one large byte slice. Acquire before
 // allocation, so the shared worker budget also bounds queued bytes.
 const asyncEncodedLimit=8<<20
 err:=bulk.ReadMemberStreams(r,p,func(d bulk.Descriptor,encoded io.Reader)error{
  if err:=ctx.Err();err!=nil{return err}
  slot:=&group[n]
  n++
  if a==nil{
   if err:=prepare(d,encoded,slot);err!=nil{return err}
  }else{
   if err:=a.AcquireBulkMember(ctx);err!=nil{return err}
   if d.EncodedBytes>asyncEncodedLimit{
    e:=prepare(d,encoded,slot)
    var prepared int64
    if e==nil{prepared=int64(d.PayloadBytes)}
    a.ReleaseBulkMember(prepared)
    if e!=nil{return e}
   }else{
    frame:=make([]byte,d.EncodedBytes)
    if _,e:=io.ReadFull(encoded,frame);e!=nil{a.ReleaseBulkMember(0);return e}
    wg.Add(1)
    go func(){
     defer wg.Done()
     var prepared int64
     defer func(){a.ReleaseBulkMember(prepared)}()
     if e:=prepare(d,bytes.NewReader(frame),slot);e!=nil{fail(e);return}
     prepared=int64(d.PayloadBytes)
    }()
   }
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
