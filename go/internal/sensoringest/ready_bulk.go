package sensoringest

import(
 "context"
 "io"
 "fmt"
 "github.com/Iron-Signal-Systems/pathfinder/wire/bulk"
)

// PreserveBulk streams bounded original members, validates encoded and raw
// hashes and records, and amortizes READY directory barriers. File fsyncs
// are unchanged. A failed envelope may have a durable prefix, but receives
// NO aggregate receipt. Exact member identities make retry idempotent.
func(s *ReadyCustody) PreserveBulk(ctx context.Context,r io.Reader,p bulk.Plan)([]CustodyReceipt,error){
 if s==nil||ctx==nil{return nil,ErrInvalidBatch}
 const groupSize=64
 group:=make([]pendingReady,0,groupSize)
 receipts:=make([]CustodyReceipt,0,len(p.Manifest.Members))
 flush:=func()error{
  got,err:=s.publishReadyGroup(group)
  if err!=nil{return err}
  receipts=append(receipts,got...)
  group=group[:0]
  return nil
 }
 err:=bulk.ReadMembers(r,p,func(d bulk.Descriptor,encoded []byte)error{
  if err:=ctx.Err();err!=nil{return err}
  raw,err:=bulk.DecodeMember(d,encoded)
  if err!=nil{return fmt.Errorf("%w: bulk member decoding",ErrInvalidBatch)}
  pending,err:=s.prepareReady(Batch{SensorID:d.SensorID,Stream:Stream(d.Stream),SchemaVersion:d.SchemaVersion,BatchID:d.BatchID,Payload:raw},d.PayloadSHA256,d.RecordCount)
  if err!=nil{return err}
  group=append(group,pending)
  if len(group)==groupSize{return flush()}
  return nil
 })
 if err!=nil{return nil,err}
 if err=ctx.Err();err!=nil{return nil,err}
 if err=flush();err!=nil{return nil,err}
 if len(receipts)!=len(p.Manifest.Members){return nil,ErrCustodyCorrupt}
 return receipts,nil
}
