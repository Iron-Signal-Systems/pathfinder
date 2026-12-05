//go:build linux || freebsd || darwin

package sender

import (
 "context"
 "encoding/binary"
 "errors"
 "fmt"
 "io"
 "os"
 "sort"
 "strings"
 "syscall"
 "time"
)

type pendingHeader struct {
 d Descriptor
 staged time.Time
 key string
}

// readHeader checks descriptor identity and on-disk size without reading or
// decompressing the payload. Admission is advisory; Load still verifies the
// full immutable artifact before any transmission.
func(p *Pool) readHeader(key string)(pendingHeader,error){
 var h pendingHeader
 if !validDigest(key){return h,ErrConflict}
 f,err:=os.OpenFile(p.path(key,".batch"),os.O_RDONLY|syscall.O_NOFOLLOW,0)
 if err!=nil{return h,err}
 defer f.Close()
 info,err:=f.Stat();if err!=nil{return h,err}
 if !info.Mode().IsRegular()||info.Size()<5||info.Size()>MaxBatchBytes+poolMetaLimit+4{return h,errors.New("sender: invalid pending file")}
 var prefix [4]byte
 if _,err=io.ReadFull(f,prefix[:]);err!=nil{return h,err}
 n:=int(binary.BigEndian.Uint32(prefix[:]))
 if n<1||n>poolMetaLimit||int64(n)>info.Size()-4{return h,errors.New("sender: invalid pending descriptor length")}
 raw:=make([]byte,n)
 if _,err=io.ReadFull(f,raw);err!=nil{return h,err}
 if err=strictJSON(raw,&h.d);err!=nil{return h,err}
 if err=h.d.validate();err!=nil{return h,err}
 if batchKey(h.d)!=key||info.Size()!=int64(4+n+h.d.EncodedBytes){return h,ErrConflict}
 h.staged=info.ModTime();h.key=key
 return h,nil
}

// rebuildHeaders runs under the exclusive pool owner and mu (or before
// publishing the newly opened pool). The on-disk namespace remains the
// authority after restart or any uncertain mutation.
func(p *Pool) rebuildHeaders()error{
 p.headersValid=false
 entries,err:=os.ReadDir(p.root);if err!=nil{return err}
 next:=make(map[string]pendingHeader)
 for _,e:=range entries{
  if !strings.HasSuffix(e.Name(),".batch"){continue}
  key:=strings.TrimSuffix(e.Name(),".batch")
  h,err:=p.readHeader(key);if err!=nil{return err}
  next[key]=h
 }
 p.headers=next;p.headersValid=true
 // A health snapshot may reconcile before the scheduler does; retain
 // the reset obligation until the coordinator consumes it.
 if p.delivering{p.admissionReset=true;p.wakeAdmission()}
 return nil
}
func(p *Pool) pendingHeaders()([]pendingHeader,error){
 p.mu.Lock()
 if p.lock==nil{p.mu.Unlock();return nil,errors.New("sender: closed pool")}
 if !p.headersValid{if err:=p.rebuildHeaders();err!=nil{p.mu.Unlock();return nil,err}}
 out:=make([]pendingHeader,0,len(p.headers))
 for _,h:=range p.headers{out=append(out,h)}
 p.mu.Unlock()
 // Sort outside the custody lock. Never read payloads or reparse durable
 // headers during ordinary polling. Load still performs full proof.
 sort.Slice(out,func(i,j int)bool{
  if out[i].staged.Equal(out[j].staged){return out[i].key<out[j].key}
  return out[i].staged.Before(out[j].staged)
 })
 return out,nil
}

type DeliveryTransport interface{
 Deliver(context.Context,Descriptor,[]byte)(Receipt,error)
}
type DeliveryEvent struct{
 Descriptor Descriptor
 Receipt Receipt
 Err error
}
type DeliveryConfig struct{
 BulkBytes int64
 Workers int
 PollInterval time.Duration
 RetryBackoff time.Duration
 TransferTimeout time.Duration
 // Report runs on the scheduler coordinator, not delivery workers. It
 // must return promptly. A nil error means durable local settlement.
 Report func(DeliveryEvent)
}

var deliveryStreams=[]string{"observations","conntrack","identity","health"}

// RunDelivery uses one shared bounded worker budget, round-robin admission
// across independent streams, and per-batch retry deadlines. An idle stream
// does not reserve workers; observation backlog can use the whole budget.
// Every retry uses the same durable descriptor and encoded bytes. No producer
// file is touched. On stop no new work is admitted and in-flight operations
// finish or time out. Only an authenticated receipt can settle an artifact.
func(p *Pool) RunDelivery(ctx context.Context,c DeliveryConfig,transport DeliveryTransport)error{
 if ctx==nil||transport==nil||c.Workers<1||c.Workers>16||c.PollInterval<=0||c.RetryBackoff<=0||c.TransferTimeout<=0{
  return errors.New("sender: invalid delivery schedule")
 }
 if c.BulkBytes!=0{return p.runBulkDelivery(ctx,c,transport)}
 p.mu.Lock()
 if p.lock==nil||p.delivering{p.mu.Unlock();return errors.New("sender: delivery pool not available")}
 p.delivering=true;p.admissionChanges=make(map[string]pendingHeader);p.admissionReset=true;p.admissionWake=make(chan struct{},1);wake:=p.admissionWake;p.mu.Unlock()
 defer func(){p.mu.Lock();p.delivering=false;p.admissionChanges=nil;p.admissionWake=nil;p.mu.Unlock()}()
 results:=make(chan DeliveryEvent,c.Workers)
 active:=map[string]bool{}
 retry:=map[string]time.Time{}
 queues:=newReadyQueues()
 cursor:=0
 ticker:=time.NewTicker(c.PollInterval);defer ticker.Stop()
 // Use a separate transfer context so operator shutdown drains already
 // admitted work, bounded by each configured transfer timeout.
 launch:=func(d Descriptor){
  key:=batchKey(d);active[key]=true
  go func(){
   e:=DeliveryEvent{Descriptor:d}
   transfer,cancel:=context.WithTimeout(context.WithoutCancel(ctx),c.TransferTimeout)
   defer cancel()
   b,err:=p.Load(d)
   if err==nil{e.Receipt,err=transport.Deliver(transfer,d,b)}
   if err==nil{err=p.Settle(d,e.Receipt)}
   e.Err=err
   results<-e
  }()
 }
 refresh:=func()error{
  changes,reset,err:=p.takeAdmissionChanges();if err!=nil{return err}
  now:=time.Now()
  if reset{
   queues=newReadyQueues()
   for key:=range retry{if _,ok:=changes[key];!ok&&!active[key]{delete(retry,key)}}
  }
  for key,h:=range changes{
   queues.remove(key)
   if h.key==""{if !active[key]{delete(retry,key)};continue}
   if active[key]{continue}
   ready:=h.staged;if ready.After(now){ready=now}
   if retry[key].After(ready){ready=retry[key]}
   queues.put(h,ready)
  }
  return nil
 }
 finish:=func(e DeliveryEvent){
  key:=batchKey(e.Descriptor);delete(active,key)
  if e.Err!=nil{
   retry[key]=time.Now().Add(c.RetryBackoff)
   // Reinsert only if the exact batch remains in the authoritative
   // advisory index. Uncertain mutation is reconciled in refresh.
   h,ok:=p.admissionHeader(key)
   if ok{queues.put(h,retry[key])}
  }else{delete(retry,key)}
  if c.Report!=nil{c.Report(e)}
 }
 drain:=func(){for len(active)>0{finish(<-results)}}
 if err:=refresh();err!=nil{return err}
 for {
  if ctx.Err()!=nil{drain();return nil}
  for len(active)<c.Workers&&ctx.Err()==nil{
   found:=false
   now:=time.Now()
   for n:=0;n<len(deliveryStreams);n++{
    i:=(cursor+n)%len(deliveryStreams);stream:=deliveryStreams[i]
    h,ok:=queues.take(stream,now)
    if !ok{continue}
    if active[h.key]{continue}
    cursor=(i+1)%len(deliveryStreams);launch(h.d);found=true;break
   }
   if !found{break}
  }
  select{
  case <-ctx.Done():drain();return nil
  case e:=<-results:finish(e)
   if err:=refresh();err!=nil{drain();return fmt.Errorf("sender: pending admission: %w",err)}
  case <-wake:
   if err:=refresh();err!=nil{drain();return fmt.Errorf("sender: pending admission: %w",err)}
  case <-ticker.C:
   if err:=refresh();err!=nil{drain();return fmt.Errorf("sender: pending admission: %w",err)}
  }
 }
}
