//go:build linux || freebsd || darwin

package sender

import(
 "encoding/json"
 "errors"
 "io"
 "os"
)

// settleGroup retains the existing .ack format and crash recovery path.
// Every receipt file is synced before linking; one shared directory sync
// makes ALL ACK names durable before any encoded artifact is unlinked.
// A second barrier makes the grouped removals durable. An interruption
// never permits an unacknowledged member to be reclaimed.
func(p *Pool) settleGroup(ds []Descriptor,rs []Receipt)(err error){
 if len(ds)==0||len(ds)>64||len(ds)!=len(rs){return ErrReceipt}
 p.mu.Lock();defer p.mu.Unlock()
 if p.lock==nil{return errors.New("sender: closed pool")}
 type item struct{key string; d Descriptor; size int64; ack []byte}
 items:=make([]item,0,len(ds))
 seen:=map[string]bool{}
 var reserve uint64
 for i,d:=range ds{
  if d.validate()!=nil||!matchReceipt(d,rs[i]){return ErrReceipt}
  key:=batchKey(d);if seen[key]{return ErrConflict};seen[key]=true
  prior,e:=p.receipt(key)
  already:=e==nil
  if already{if prior.Descriptor!=d{return ErrConflict}}else if !errors.Is(e,os.ErrNotExist){return e}
  // The authenticated receipt proves the exact original already exists
  // at the receiver. Recheck local identity and size, not payload bytes
  // already streamed and hashed. Recovery still independently validates
  // any pending artifacts after an uncertain mutation.
  old,e:=p.readHeader(key)
  exists:=e==nil
  var size int64
  if exists{
   if old.d!=d{return ErrConflict}
   info,e:=os.Lstat(p.path(key,".batch"));if e!=nil{return e}
   size=info.Size()+poolMetaLimit
  }else if !already||!errors.Is(e,os.ErrNotExist){return e}
  var ack []byte
  if !already{
   ack,e=json.Marshal(settlement{d,rs[i]});if e!=nil{return e}
   if len(ack)>poolMetaLimit{return ErrReceipt}
   // Reserve a conservative per-file overhead as well as actual bytes.
   reserve+=uint64(len(ack))+volumeOverhead
  }
  items=append(items,item{key:key,d:d,size:size,ack:ack})
 }
 var reservation *VolumeReservation
 if reserve>0{reservation,err=p.budget.reserve(p.root,reserve,true);if err!=nil{return err}}
 defer func(){
  if reservation!=nil{err=errors.Join(err,reservation.Release())}
  if err!=nil{p.accountingValid=false;p.headersValid=false;p.receiptsValid=false;p.wakeAdmission()}
 }()
 for _,v:=range items{
  if len(v.ack)==0{continue}
  if err=p.publishGroupACK(v.key,v.ack);err!=nil{return err}
  p.account(int64(len(v.ack)))
 }
 if err=p.syncDir();err!=nil{return err}
 for _,v:=range items{
  if v.size>0{if err=os.Remove(p.path(v.key,".batch"));err!=nil{return err};p.account(-v.size)}
 }
 if err=p.syncDir();err!=nil{return err}
 for _,v:=range items{
  if p.headersValid{delete(p.headers,v.key);p.noteAdmission(v.key,pendingHeader{})}
  if p.receiptsValid{p.indexReceipt(v.key,v.d)}
 }
 return nil
}

// Caller holds exclusive pool mutation ownership and supplies group barrier.
func(p *Pool) publishGroupACK(key string,b []byte)error{
 f,err:=os.CreateTemp(p.root,".pending-");if err!=nil{return err}
 defer os.Remove(f.Name())
 n,err:=f.Write(b)
 if err==nil&&n!=len(b){err=io.ErrShortWrite}
 if err==nil{err=f.Sync()}
 if err=errors.Join(err,f.Close());err!=nil{return err}
 if err=os.Link(f.Name(),p.path(key,".ack"));err!=nil{return err}
 return os.Remove(f.Name())
}
