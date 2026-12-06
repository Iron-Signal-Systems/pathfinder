//go:build linux || freebsd || darwin

package sender

import (
 "bytes"
 "crypto/sha256"
 "encoding/binary"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "math"
 "os"
 "path/filepath"
 "strings"
 "sync"
 "syscall"
)

var ErrPoolCapacity=errors.New("sender: delivery pool capacity exhausted")
const poolMetaLimit=16<<10

// Pool owns a private, single-filesystem delivery directory. A process-wide
// flock excludes a second sender. The logical byte bound includes a reserved
// receipt allowance for each outstanding batch. Physical free-space reserve,
// producer ownership claims, and receipt compaction remain separate gates.
type Pool struct{
 mu sync.Mutex
 root string
 limit int64
 lock *os.File
 delivering bool
 rolling bool
 budget *VolumeBudget
 // Single exclusive pool owner; all custody mutations hold mu.
 accounted int64
 accountingValid bool
 headers map[string]pendingHeader
 headersValid bool
 receipts map[string]map[string]Descriptor
 receiptsValid bool
 admissionChanges map[string]pendingHeader
 admissionReset bool
 admissionWake chan struct{}
}
type settlement struct{
 Descriptor Descriptor `json:"descriptor"`
 Receipt Receipt `json:"receipt"`
}
func batchKey(d Descriptor)string{
 h:=sha256.Sum256([]byte(d.SensorID+"\x00"+d.Stream+"\x00"+d.BatchID))
 return hex.EncodeToString(h[:])
}
func OpenPool(root string,limit int64)(*Pool,error){return OpenPoolWithBudget(root,limit,nil)}
func OpenPoolWithBudget(root string,limit int64,budget *VolumeBudget)(*Pool,error){return openPool(root,limit,budget,"")}

// OpenBulkPoolWithBudget reconciles metadata and durable receipts without
// reading unacknowledged payloads. Bulk delivery independently proves the
// original encoded bytes during streaming; the receiver verifies raw data.
// The managed sensor/schema fence is checked before any recovery cleanup.
func OpenBulkPoolWithBudget(root string,limit int64,budget *VolumeBudget,sensor string)(*Pool,error){
 if !identity.MatchString(sensor){return nil,ErrConflict}
 return openPool(root,limit,budget,sensor)
}
func openPool(root string,limit int64,budget *VolumeBudget,bulkSensor string)(*Pool,error){
 if !filepath.IsAbs(root)||limit<=poolMetaLimit{return nil,errors.New("sender: invalid pool configuration")}
 if err:=os.MkdirAll(root,0700);err!=nil{return nil,err}
 info,err:=os.Lstat(root)
 if err!=nil{return nil,err}
 if !info.IsDir()||info.Mode().Perm()&0077!=0{return nil,errors.New("sender: pool requires private real directory")}
 if err:=budget.checkRoot(root);err!=nil{return nil,err}
 f,err:=os.OpenFile(filepath.Join(root,".lock"),os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW,0600)
 if err!=nil{return nil,err}
 if err=syscall.Flock(int(f.Fd()),syscall.LOCK_EX|syscall.LOCK_NB);err!=nil{f.Close();return nil,err}
 p:=&Pool{root:root,limit:limit,lock:f,budget:budget}
 if bulkSensor!=""{
  if err=p.recoverBulk(bulkSensor);err!=nil{p.Close();return nil,err}
  return p,nil
 }
 if err=p.recover();err!=nil{p.Close();return nil,err}
 if _,err=p.used();err!=nil{p.Close();return nil,err}
 if err=p.rebuildHeaders();err!=nil{p.Close();return nil,err}
 if err=p.rebuildReceipts();err!=nil{p.Close();return nil,err}
 return p,nil
}
func(p *Pool) Close()error{
 p.mu.Lock();defer p.mu.Unlock()
 if p.lock==nil{return nil}
 if p.delivering||p.rolling{return errors.New("sender: stop delivery and rollover before closing pool")}
 f:=p.lock;p.lock=nil
 return f.Close()
}
func(p *Pool) syncDir()error{
 f,err:=os.Open(p.root);if err!=nil{return err}
 return errors.Join(f.Sync(),f.Close())
}
func(p *Pool) path(key,suffix string)string{return filepath.Join(p.root,key+suffix)}
func readBounded(path string,limit int64)([]byte,error){
 info,err:=os.Lstat(path);if err!=nil{return nil,err}
 if !info.Mode().IsRegular()||info.Size()>limit||info.Size()<1{return nil,errors.New("sender: invalid pool artifact")}
 f,err:=os.OpenFile(path,os.O_RDONLY|syscall.O_NOFOLLOW,0);if err!=nil{return nil,err}
 defer f.Close()
 b,err:=io.ReadAll(io.LimitReader(f,limit+1));if err!=nil{return nil,err}
 if int64(len(b))!=info.Size(){return nil,errors.New("sender: pool artifact size changed")}
 return b,nil
}
func strictJSON(b []byte,v any)error{
 dec:=json.NewDecoder(bytes.NewReader(b));dec.DisallowUnknownFields()
 if err:=dec.Decode(v);err!=nil{return err}
 var extra any
 if err:=dec.Decode(&extra);err!=io.EOF{return errors.New("sender: trailing metadata")}
 return nil
}
func(p *Pool) publish(path string,b []byte)error{
 f,err:=os.CreateTemp(p.root,".pending-");if err!=nil{return err}
 defer os.Remove(f.Name())
 n,err:=f.Write(b)
 if err==nil&&n!=len(b){err=io.ErrShortWrite}
 if err==nil{err=f.Sync()}
 if err=errors.Join(err,f.Close());err!=nil{return err}
 // No replacement of an already-published identity.
 if err=os.Link(f.Name(),path);err!=nil{return err}
 if err=p.syncDir();err!=nil{return err}
 if err=os.Remove(f.Name());err!=nil{return err}
 return p.syncDir()
}
func packArtifact(d Descriptor,encoded []byte)([]byte,error){
 if err:=ValidateArtifact(d,encoded);err!=nil{return nil,err}
 header,err:=json.Marshal(d);if err!=nil{return nil,err}
 if len(header)>poolMetaLimit{return nil,errors.New("sender: descriptor too large")}
 b:=make([]byte,4+len(header)+len(encoded))
 binary.BigEndian.PutUint32(b,uint32(len(header)))
 copy(b[4:],header);copy(b[4+len(header):],encoded)
 return b,nil
}
// readArtifact checks the immutable descriptor and encoded digest without
// repeatedly decompressing bytes already proven at stage/recovery.
func(p *Pool) readArtifact(key string)(Descriptor,[]byte,error){
 var d Descriptor
 b,err:=readBounded(p.path(key,".batch"),MaxBatchBytes+poolMetaLimit+4)
 if err!=nil{return d,nil,err}
 if len(b)<4{return d,nil,errors.New("sender: short pool artifact")}
 n:=int(binary.BigEndian.Uint32(b))
 if n<1||n>poolMetaLimit||n>len(b)-4{return d,nil,errors.New("sender: invalid descriptor length")}
 if err=strictJSON(b[4:4+n],&d);err!=nil{return d,nil,err}
 if batchKey(d)!=key{return d,nil,ErrConflict}
 encoded:=b[4+n:]
 if err=d.validate();err!=nil{return d,nil,err}
 if len(encoded)!=d.EncodedBytes||digest(encoded)!=d.EncodedSHA256{return d,nil,errors.New("sender: encoded artifact mismatch")}
 return d,encoded,nil
}
func(p *Pool) load(key string)(Descriptor,[]byte,error){
 d,b,err:=p.readArtifact(key);if err!=nil{return d,nil,err}
 if err=ValidateArtifact(d,b);err!=nil{return d,nil,err}
 return d,b,nil
}
func matchReceipt(d Descriptor,r Receipt)bool{
 return r.SensorID==d.SensorID&&r.Stream==d.Stream&&r.BatchID==d.BatchID&&
 r.SHA256==d.PayloadSHA256&&r.RecordCount==d.RecordCount
}
func(p *Pool) receipt(key string)(settlement,error){
 var s settlement
 b,err:=readBounded(p.path(key,".ack"),poolMetaLimit)
 if err!=nil{return s,err}
 if err=strictJSON(b,&s);err!=nil{return s,err}
 if s.Descriptor.validate()!=nil||batchKey(s.Descriptor)!=key||!matchReceipt(s.Descriptor,s.Receipt){return s,ErrReceipt}
 return s,nil
}
func(p *Pool) used()(int64,error){
 if p.accountingValid{return p.accounted,nil}
 entries,err:=os.ReadDir(p.root);if err!=nil{return 0,err}
 var total int64
 for _,e:=range entries{
  name:=e.Name()
  if name==".lock"{continue}
  info,err:=e.Info();if err!=nil{return 0,err}
  if !info.Mode().IsRegular()||info.Size()<0{return 0,errors.New("sender: unexpected pool object")}
  size:=info.Size()
  if strings.HasSuffix(name,".batch"){
   if size>math.MaxInt64-poolMetaLimit{return 0,errors.New("sender: pool accounting overflow")}
   size+=poolMetaLimit
  }
  if size>math.MaxInt64-total{return 0,errors.New("sender: pool accounting overflow")}
  total+=size
 }
 p.accounted=total;p.accountingValid=true
 return total,nil
}
// Mutations are serialized by mu. An uncertain filesystem result forces
// reconciliation on the next admission, rather than trusting stale bytes.
func(p *Pool) account(delta int64){
 if !p.accountingValid{return}
 if delta<0&&p.accounted < -delta||delta>0&&p.accounted>math.MaxInt64-delta{
  p.accountingValid=false;return
 }
 p.accounted+=delta
}

// Stage returns true if the exact identity was already durably settled.
// A successful unsettled stage transfers no producer ownership on its own.
func(p *Pool) Stage(d Descriptor,encoded []byte)(bool,error){
 b,err:=packArtifact(d,encoded);if err!=nil{return false,err}
 p.mu.Lock();defer p.mu.Unlock()
 if p.lock==nil{return false,errors.New("sender: closed pool")}
 key:=batchKey(d)
 if s,e:=p.receipt(key);e==nil{
  if s.Descriptor!=d{return false,ErrConflict}
  return true,p.syncDir()
 }else if !errors.Is(e,os.ErrNotExist){return false,e}
 if old,existing,e:=p.readArtifact(key);e==nil{
  if old!=d||!bytes.Equal(existing,encoded){return false,ErrConflict}
  if err=p.syncDir();err!=nil{p.headersValid=false;return false,err}
  // An uncertain prior publication may have left a durable artifact.
  // Refresh its advisory membership if the cache was still valid.
  if p.headersValid{if _,ok:=p.headers[key];!ok{p.headersValid=false}}
  return false,nil
 }else if !errors.Is(e,os.ErrNotExist){return false,e}
 used,err:=p.used();if err!=nil{return false,err}
 if int64(len(b))+poolMetaLimit>p.limit-used{return false,ErrPoolCapacity}
 err=p.budget.write(p.root,uint64(len(b)),false,func()error{return p.publish(p.path(key,".batch"),b)})
 if err!=nil{p.accountingValid=false;p.headersValid=false;p.wakeAdmission();return false,err}
 p.account(int64(len(b))+poolMetaLimit)
 if p.headersValid{
  info,e:=os.Lstat(p.path(key,".batch"))
  if e!=nil||!info.Mode().IsRegular()||info.Size()!=int64(len(b)){p.headersValid=false}else{h:=pendingHeader{d:d,staged:info.ModTime(),key:key};p.headers[key]=h;p.noteAdmission(key,h)}
 }
 return false,nil
}
// Pending verifies all immutable pending artifacts and returns descriptors.
// It never acknowledges or removes an unacknowledged artifact.
func(p *Pool) Pending()([]Descriptor,error){
 p.mu.Lock();defer p.mu.Unlock()
 if p.lock==nil{return nil,errors.New("sender: closed pool")}
 entries,err:=os.ReadDir(p.root);if err!=nil{return nil,err}
 out:=[]Descriptor{}
 for _,e:=range entries{
  if !strings.HasSuffix(e.Name(),".batch"){continue}
  d,_,err:=p.load(strings.TrimSuffix(e.Name(),".batch"));if err!=nil{return nil,err}
  out=append(out,d)
 }
 return out,nil
}
func(p *Pool) Load(d Descriptor)([]byte,error){
 p.mu.Lock()
 if p.lock==nil{p.mu.Unlock();return nil,errors.New("sender: closed pool")}
 old,b,err:=p.readArtifact(batchKey(d))
 p.mu.Unlock()
 if err!=nil{return nil,err}
 if old!=d{return nil,ErrConflict}
 // The buffer is exclusively owned by this caller; CPU-intensive proof
 // must not hold the shared pool lock or delay peer admission.
 if err=ValidateArtifact(d,b);err!=nil{return nil,err}
 return b,nil
}
// Settle must be called with a receipt returned from authenticated Deliver.
// Persist exact receipt before unlinking the encoded backlog artifact.
func(p *Pool) Settle(d Descriptor,r Receipt)(err error){
 p.mu.Lock();defer p.mu.Unlock()
 if p.lock==nil{return errors.New("sender: closed pool")}
 if d.validate()!=nil||!matchReceipt(d,r){return ErrReceipt}
 key:=batchKey(d)
 prior,err:=p.receipt(key)
 already:=err==nil
 if already{
  if prior.Descriptor!=d{return ErrConflict}
 }else if !errors.Is(err,os.ErrNotExist){return err}
 // Read/hash the immutable encoded artifact once. The exclusive pool
 // owner holds mu from verification through receipt publication and unlink.
 old,_,err:=p.readArtifact(key)
 exists:=err==nil
 var batchSize int64
 if exists{
  if old!=d{return ErrConflict}
  info,e:=os.Lstat(p.path(key,".batch"));if e!=nil{return e}
  batchSize=info.Size()+poolMetaLimit
 }else if !errors.Is(err,os.ErrNotExist)||!already{return err}
 // Any error after this point may follow partial durable mutation.
 defer func(){if err!=nil{p.accountingValid=false;p.headersValid=false;p.receiptsValid=false;p.wakeAdmission()}}()
 if !already{
  b,e:=json.Marshal(settlement{d,r});if e!=nil{return e}
  if len(b)>poolMetaLimit{return ErrReceipt}
  if e=p.budget.write(p.root,uint64(len(b)),true,func()error{return p.publish(p.path(key,".ack"),b)});e!=nil{return e}
  p.account(int64(len(b)))
 }
 if err=p.syncDir();err!=nil{return err}
 if exists{
  if err=os.Remove(p.path(key,".batch"));err!=nil{return err}
  p.account(-batchSize)
 }
 if err=p.syncDir();err!=nil{return err}
 if p.headersValid{delete(p.headers,key);p.noteAdmission(key,pendingHeader{})}
 if p.receiptsValid{p.indexReceipt(key,d)}
 return nil
}
// Recover validates the namespace and exact settled identities before any
// cleanup. Pending temporary files were never a published custody boundary.
func(p *Pool) recover()error{
 entries,err:=os.ReadDir(p.root);if err!=nil{return err}
 for _,e:=range entries{
  name:=e.Name()
  if name==".lock"{continue}
  if strings.HasPrefix(name,".pending-"){
   info,err:=e.Info();if err!=nil{return err}
   if !info.Mode().IsRegular(){return errors.New("sender: unsafe pending object")}
   continue
  }
  suffix:=filepath.Ext(name);key:=strings.TrimSuffix(name,suffix)
  if !validDigest(key){return fmt.Errorf("sender: unknown pool artifact %q",name)}
  switch suffix{
  case ".batch":if _,_,err=p.load(key);err!=nil{return err}
  case ".ack":if _,err=p.receipt(key);err!=nil{return err}
  default:return fmt.Errorf("sender: unknown pool artifact %q",name)
  }
 }
 for _,e:=range entries{
  name:=e.Name()
  if strings.HasPrefix(name,".pending-"){if err=os.Remove(p.path(name,""));err!=nil{return err}}
  if strings.HasSuffix(name,".ack"){
   key:=strings.TrimSuffix(name,".ack")
   s,err:=p.receipt(key);if err!=nil{return err}
   if old,_,err:=p.load(key);err==nil{
    if old!=s.Descriptor{return ErrConflict}
    if err=p.syncDir();err!=nil{return err}
    if err=os.Remove(p.path(key,".batch"));err!=nil{return err}
   }else if !errors.Is(err,os.ErrNotExist){return err}
  }
 }
 return p.syncDir()
}
