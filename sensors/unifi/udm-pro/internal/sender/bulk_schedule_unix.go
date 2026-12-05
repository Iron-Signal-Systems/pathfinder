//go:build linux || freebsd || darwin

package sender

import(
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "io"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/wire/bulk"
)

// selectBulkPlan makes a single bounded pass across sorted pending metadata.
// Each lane is admitted in round-robin order; an idle lane reserves nothing.
// The wire limit includes the canonical manifest and framing. BuildPlan
// remains the authority and independently checks the accumulated limits.
func selectBulkPlan(headers []pendingHeader,limit int64)(bulk.Plan,error){
 lanes:=make(map[string][]pendingHeader)
 for _,h:=range headers{lanes[h.d.Stream]=append(lanes[h.d.Stream],h)}
 var members []bulk.Descriptor
 var wire,raw,records int64
 empty,_:=json.Marshal(bulk.Manifest{Members:[]bulk.Descriptor{}})
 wire=12+int64(len(empty))
 for len(members)<bulk.MaxMembers{
  advanced:=false
  for _,stream:=range deliveryStreams{
   if len(members)>=bulk.MaxMembers{break}
   lane:=lanes[stream];if len(lane)==0{continue}
   d:=bulk.Descriptor(lane[0].d)
   meta,err:=json.Marshal(d);if err!=nil{return bulk.Plan{},err}
   extra:=int64(len(meta)+d.EncodedBytes)
   if len(members)>0{extra++}
   if wire+extra>limit||raw+int64(d.PayloadBytes)>bulk.MaxRawBytes||records+int64(d.RecordCount)>bulk.MaxRecords{continue}
   members=append(members,d);lanes[stream]=lane[1:]
   wire+=extra;raw+=int64(d.PayloadBytes);records+=int64(d.RecordCount)
   advanced=true
  }
  if !advanced{break}
 }
 if len(members)==0{return bulk.Plan{},errors.New("sender: no pending member fits bulk limits")}
 return bulk.BuildPlan(bulk.Manifest{Members:members},limit)
}

// openBulkMember reads only one original compressed artifact at a time.
// Stage/recovery verified the raw evidence. The wire writer hashes the
// encoded bytes again and the receiver validates the decoded evidence.
// Exclusive process ownership and a single delivery worker prevent reclaim
// of a pending member while its transfer is active.
func(p *Pool) openBulkMember(d bulk.Descriptor)(io.ReadCloser,error){
 old,b,err:=p.readArtifact(batchKey(Descriptor(d)))
 if err!=nil{return nil,err}
 if old!=Descriptor(d){return nil,ErrConflict}
 return io.NopCloser(bytes.NewReader(b)),nil
}

func waitBulk(ctx context.Context,d time.Duration)bool{
 t:=time.NewTimer(d);defer t.Stop()
 select{case <-ctx.Done():return false;case <-t.C:return true}
}

// A failed aggregate request is retried after endpoint-wide backoff. No
// other member or lane bypasses it. This prevents the previous millions of
// connection attempts during an outage. Rollover remains independent.
func(p *Pool) runBulkDelivery(ctx context.Context,c DeliveryConfig,transport DeliveryTransport)error{
 t,ok:=transport.(BulkDeliveryTransport)
 if !ok||c.Workers!=1||c.BulkBytes<8<<20||c.BulkBytes>bulk.MaxWireBytes{return errors.New("sender: explicit bulk transport, 1 worker and bounded size required")}
 p.mu.Lock()
 if p.lock==nil||p.delivering{p.mu.Unlock();return errors.New("sender: delivery pool not available")}
 p.delivering=true;p.admissionChanges=make(map[string]pendingHeader);p.admissionReset=true;p.admissionWake=make(chan struct{},1);p.mu.Unlock()
 defer func(){p.mu.Lock();p.delivering=false;p.admissionChanges=nil;p.admissionWake=nil;p.mu.Unlock()}()
 report:=func(d Descriptor,r Receipt,err error){if c.Report!=nil{c.Report(DeliveryEvent{Descriptor:d,Receipt:r,Err:err})}}
 for ctx.Err()==nil{
  headers,err:=p.pendingHeaders();if err!=nil{return err}
  if len(headers)==0{if !waitBulk(ctx,c.PollInterval){return nil};continue}
  plan,err:=selectBulkPlan(headers,c.BulkBytes);if err!=nil{return err}
  for ctx.Err()==nil{
   // Like the original scheduler, stop admitting new work on shutdown;
   // an admitted request drains within its configured deadline.
   transfer,cancel:=context.WithTimeout(context.WithoutCancel(ctx),c.TransferTimeout)
   response,e:=t.DeliverBulk(transfer,plan,p.openBulkMember)
   cancel()
   if e==nil{if e=bulk.ValidateResponse(plan,response);e!=nil{e=ErrReceipt}}
   if e!=nil{
    // Count one failed request, not thousands of member failures.
    report(Descriptor(plan.Manifest.Members[0]),Receipt{},e)
    if errors.Is(e,ErrConflict)||errors.Is(e,ErrReceipt){return e}
    if !waitBulk(ctx,c.RetryBackoff){return nil}
    continue
   }
   // Receipt publication is grouped separately from transport. An
   // uncertain local mutation stops delivery and forces reopen/recovery.
   for n:=0;n<len(plan.Manifest.Members);n+=64{
    end:=min(n+64,len(plan.Manifest.Members))
    ds:=make([]Descriptor,0,end-n);rs:=make([]Receipt,0,end-n)
    for i:=n;i<end;i++{ds=append(ds,Descriptor(plan.Manifest.Members[i]));rs=append(rs,Receipt(response.Receipts[i]))}
    if e=p.settleGroup(ds,rs);e!=nil{report(ds[0],Receipt{},e);return e}
    for i,d:=range ds{report(d,rs[i],nil)}
   }
   break
  }
 }
 return nil
}
