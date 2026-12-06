//go:build linux || freebsd || darwin

package sender

import(
 "encoding/binary"
 "os"
 "syscall"
 "context"
 "encoding/json"
 "errors"
 "io"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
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

// openBulkMember streams directly from the immutable pool file after
// checking its exact descriptor and physical length. bulk.Write hashes the
// encoded body during transmission, so do not allocate/read/hash it twice.
// Stage/recovery proved raw bytes; the receiver independently proves them.
func(p *Pool) openBulkMember(d bulk.Descriptor)(io.ReadCloser,error){
 key:=batchKey(Descriptor(d))
 f,err:=os.OpenFile(p.path(key,".batch"),os.O_RDONLY|syscall.O_NOFOLLOW,0)
 if err!=nil{return nil,err}
 fail:=func(e error)(io.ReadCloser,error){_ = f.Close();return nil,e}
 info,err:=f.Stat();if err!=nil{return fail(err)}
 if !info.Mode().IsRegular()||info.Size()<5||info.Size()>MaxBatchBytes+poolMetaLimit+4{return fail(ErrConflict)}
 var prefix [4]byte
 if _,err=io.ReadFull(f,prefix[:]);err!=nil{return fail(err)}
 n:=int(binary.BigEndian.Uint32(prefix[:]))
 if n<1||n>poolMetaLimit||int64(4+n+d.EncodedBytes)!=info.Size(){return fail(ErrConflict)}
 raw:=make([]byte,n)
 if _,err=io.ReadFull(f,raw);err!=nil{return fail(err)}
 var old Descriptor
 if err=strictJSON(raw,&old);err!=nil{return fail(err)}
 if old.validate()!=nil||old!=Descriptor(d){return fail(ErrConflict)}
 return f,nil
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
   // Cancellation interrupts the HTTP request immediately. A receiver
   // may have preserved a prefix or the whole request; without the exact
   // authenticated receipt, keep the source and replay on restart.
   transfer,cancel:=context.WithTimeout(ctx,c.TransferTimeout)
   response,e:=t.DeliverBulk(transfer,plan,p.openBulkMember)
   cancel()
   if e==nil{if e=bulk.ValidateResponse(plan,response);e!=nil{e=ErrReceipt}}
   if e!=nil{
    if ctx.Err()!=nil{return nil}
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
