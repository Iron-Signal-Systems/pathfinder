package sender

import (
    "bytes"
    "encoding/json"
    "errors"
    "fmt"
    "io"
    "os"
    "path/filepath"
    "strings"
    "sync"
    "syscall"
)

// Spool is an exclusive, process-owned staging store. Stage does not
// authorize producer deletion: a separate release-membership ledger must
// prove every original before the producer relinquishes its ownership.
// All operations serialize only filesystem state transitions, not HTTPS.
var ErrSpoolFull = errors.New("sender: spool capacity exhausted")
const metadataLimit = 16 << 10

type Spool struct {
    mu sync.Mutex
    root string
    lock *os.File
    maxBytes int64
    charged int64
    entries map[string]Entry
    dirty bool
}
type Entry struct {
    Descriptor Descriptor
    Receipt *Receipt
}

func syncDir(path string) error {
    f,e:=os.Open(path);if e!=nil{return e};defer f.Close();return f.Sync()
}
func OpenSpool(root string,maxBytes int64)(*Spool,error){
    if !filepath.IsAbs(root)||filepath.Clean(root)!=root||maxBytes<1{return nil,errors.New("sender: invalid spool configuration")}
    if e:=os.Mkdir(root,0700);e!=nil&&!errors.Is(e,os.ErrExist){return nil,e}
    info,e:=os.Lstat(root);if e!=nil{return nil,e}
    if !info.IsDir()||info.Mode().Perm()!=0700{return nil,errors.New("sender: spool requires private directory")}
    f,e:=os.OpenFile(filepath.Join(root,".lock"),os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW,0600);if e!=nil{return nil,e}
    if e=syscall.Flock(int(f.Fd()),syscall.LOCK_EX|syscall.LOCK_NB);e!=nil{f.Close();return nil,e}
    s:=&Spool{root:root,lock:f,maxBytes:maxBytes}
    if e=syncDir(filepath.Dir(root));e==nil{e=syncDir(root)}
    if e!=nil{s.Close();return nil,e}
    if e=s.reindex();e!=nil{s.Close();return nil,e}
    return s,nil
}
func(s *Spool) Close()error{
    s.mu.Lock();defer s.mu.Unlock()
    if s.lock==nil{return nil};e:=s.lock.Close();s.lock=nil;return e
}
func spoolKey(d Descriptor)string{
    return digest([]byte(d.SensorID+"\x00"+d.Stream+"\x00"+d.BatchID))
}
func readBounded(path string,limit int)([]byte,error){
    info,e:=os.Lstat(path);if e!=nil{return nil,e}
    if !info.Mode().IsRegular()||info.Mode().Perm()!=0600||info.Size()>int64(limit)||info.Size()<1{return nil,errors.New("sender: invalid spool file")}
    f,e:=os.Open(path);if e!=nil{return nil,e};defer f.Close()
    after,e:=f.Stat();if e!=nil{return nil,e};if !os.SameFile(info,after){return nil,errors.New("sender: spool file changed")}
    b,e:=io.ReadAll(io.LimitReader(f,int64(limit)+1));if e!=nil{return nil,e}
    if int64(len(b))!=info.Size(){return nil,errors.New("sender: spool file size changed")};return b,nil
}
func decodeFile(path string,v any)error{
    b,e:=readBounded(path,metadataLimit);if e!=nil{return e}
    dec:=json.NewDecoder(bytes.NewReader(b));dec.DisallowUnknownFields()
    if e=dec.Decode(v);e!=nil{return e}
    var extra any;if e=dec.Decode(&extra);e!=io.EOF{return errors.New("sender: trailing metadata")};return nil
}
func writeNew(path string,b []byte)error{
    f,e:=os.OpenFile(path,os.O_WRONLY|os.O_CREATE|os.O_EXCL,0600);if e!=nil{return e}
    defer f.Close()
    n,e:=f.Write(b);if e!=nil{return e};if n!=len(b){return io.ErrShortWrite}
    if e=f.Sync();e!=nil{return e};return f.Close()
}
func matches(d Descriptor,r Receipt)bool{
    return r.SensorID==d.SensorID&&r.Stream==d.Stream&&r.BatchID==d.BatchID&&r.SHA256==d.PayloadSHA256&&r.RecordCount==d.RecordCount
}
func(s *Spool) inspect(dir,key string)(Entry,error){
    var v Entry
    info,e:=os.Lstat(dir);if e!=nil{return v,e}
    if !info.IsDir()||info.Mode().Perm()!=0700{return v,errors.New("sender: unsafe spool entry")}
    if e=decodeFile(filepath.Join(dir,"descriptor.json"),&v.Descriptor);e!=nil{return v,e}
    if e=v.Descriptor.validate();e!=nil{return v,e};if spoolKey(v.Descriptor)!=key{return v,errors.New("sender: spool key mismatch")}
    var r Receipt
    e=decodeFile(filepath.Join(dir,"receipt.json"),&r)
    if e==nil{
        if !matches(v.Descriptor,r){return v,ErrReceipt}
        v.Receipt=&r
    }else if !errors.Is(e,os.ErrNotExist){return v,e}
    b,e:=readBounded(filepath.Join(dir,"payload"),MaxBatchBytes)
    if errors.Is(e,os.ErrNotExist)&&v.Receipt!=nil{return v,nil}
    if e!=nil{return v,e}
    if e=ValidateArtifact(v.Descriptor,b);e!=nil{return v,e};return v,nil
}
// recover removes only unpublished transaction directories and incomplete
// receipt temporaries. A published corrupt entry fails closed. No pending
// evidence is reclaimed. Settled payloads may remain after an interrupted
// unlink; retrying Settle completes the transition.
func(s *Spool) recover()([]Entry,error){
    dirs,e:=os.ReadDir(s.root);if e!=nil{return nil,e}
    out:=make([]Entry,0)
    for _,d:=range dirs{
        name:=d.Name();path:=filepath.Join(s.root,name)
        if name==".lock"{continue}
        if strings.HasPrefix(name,".stage-"){
            if !d.IsDir(){return nil,errors.New("sender: unsafe stage directory")}
            children,e:=os.ReadDir(path);if e!=nil{return nil,e}
            for _,c:=range children{
                if (c.Name()!="descriptor.json"&&c.Name()!="payload")||!c.Type().IsRegular(){return nil,errors.New("sender: unexpected stage contents")}
                if e=os.Remove(filepath.Join(path,c.Name()));e!=nil{return nil,e}
            }
            if e=os.Remove(path);e!=nil{return nil,e};if e=syncDir(s.root);e!=nil{return nil,e};continue
        }
        if !validDigest(name)||!d.IsDir(){return nil,errors.New("sender: unexpected spool entry")}
        v,e:=s.inspect(path,name);if e!=nil{return nil,fmt.Errorf("sender: entry %s: %w",name,e)}
        if e=os.Remove(filepath.Join(path,".receipt.tmp"));e!=nil&&!errors.Is(e,os.ErrNotExist){return nil,e}
        if e=syncDir(path);e!=nil{return nil,e}
        out=append(out,v)
    }
    return out,nil
}
func(s *Spool) Entries()([]Entry,error){
    s.mu.Lock();defer s.mu.Unlock()
    if s.lock==nil{return nil,os.ErrClosed}
    if e:=s.ensureIndex();e!=nil{return nil,e}
    out:=make([]Entry,0,len(s.entries))
    for _,v:=range s.entries{if v.Receipt!=nil{r:=*v.Receipt;v.Receipt=&r};out=append(out,v)}
    return out,nil
}
// Byte budget counts logical on-disk file contents, including retained
// settlement metadata. Filesystem allocation/reserve requires an additional
// device-level budget before enabling capture integration.
func(s *Spool) used()(int64,error){
    var total int64
    e:=filepath.WalkDir(s.root,func(p string,d os.DirEntry,e error)error{
        if e!=nil{return e};if d.IsDir(){return nil}
        i,e:=d.Info();if e!=nil{return e};if !i.Mode().IsRegular(){return errors.New("sender: unsafe spool file")}
        if i.Size()>int64(^uint64(0)>>1)-total{return ErrSpoolFull};total+=i.Size();return nil
    });return total,e
}
// Rebuild after uncertain filesystem transitions, not for every batch.
func(s *Spool) reindex()error{
    entries,e:=s.recover();if e!=nil{return e}
    n,e:=s.used();if e!=nil{return e}
    m:=make(map[string]Entry,len(entries))
    for _,v:=range entries{
        if v.Receipt==nil{if n>int64(^uint64(0)>>1)-metadataLimit{return ErrSpoolFull};n+=metadataLimit}
        m[spoolKey(v.Descriptor)]=v
    }
    if e=syncDir(s.root);e!=nil{return e}
    s.charged=n;s.entries=m;s.dirty=false;return nil
}
func(s *Spool) ensureIndex()error{if s.dirty{return s.reindex()};return nil}
func(s *Spool) Stage(d Descriptor,encoded []byte)error{
    s.mu.Lock();defer s.mu.Unlock()
    if s.lock==nil{return os.ErrClosed}
    if e:=ValidateArtifact(d,encoded);e!=nil{return e}
    if e:=s.ensureIndex();e!=nil{return e}
    key:=spoolKey(d);dest:=filepath.Join(s.root,key)
    if prior,ok:=s.entries[key];ok{
        if prior.Descriptor!=d{return ErrConflict}
        _,e:=s.inspect(dest,key);return e
    }
    if _,e:=os.Lstat(dest);!errors.Is(e,os.ErrNotExist){return errors.New("sender: unindexed spool entry")}
    b,e:=json.Marshal(d);if e!=nil{return e}
    need:=int64(len(b)+len(encoded)+metadataLimit)
    if s.charged>s.maxBytes||need>s.maxBytes-s.charged{return ErrSpoolFull}
    s.dirty=true
    tmp,e:=os.MkdirTemp(s.root,".stage-");if e!=nil{return e}
    // Leave interrupted unpublished state for recovery.
    if e=writeNew(filepath.Join(tmp,"descriptor.json"),b);e!=nil{return e}
    if e=writeNew(filepath.Join(tmp,"payload"),encoded);e!=nil{return e}
    if e=syncDir(tmp);e!=nil{return e}
    if e=os.Rename(tmp,dest);e!=nil{return e}
    if e=syncDir(s.root);e!=nil{return e}
    s.entries[key]=Entry{Descriptor:d};s.charged+=need;s.dirty=false;return nil
}
func(s *Spool) Load(d Descriptor)([]byte,error){
    s.mu.Lock();defer s.mu.Unlock()
    if s.lock==nil{return nil,os.ErrClosed}
    key:=spoolKey(d);dir:=filepath.Join(s.root,key)
    v,e:=s.inspect(dir,key);if e!=nil{return nil,e}
    if v.Descriptor!=d{return nil,ErrConflict}
    if v.Receipt!=nil{return nil,errors.New("sender: batch already settled")}
    return readBounded(filepath.Join(dir,"payload"),MaxBatchBytes)
}
// Settle persists the matching receiver receipt before removing the
// encoded artifact. It is idempotent after a lost local response. The
// caller must use the receipt from authenticated Client.Deliver.
func(s *Spool) Settle(d Descriptor,r Receipt)error{
    s.mu.Lock();defer s.mu.Unlock()
    if s.lock==nil{return os.ErrClosed}
    if !matches(d,r){return ErrReceipt}
    if e:=s.ensureIndex();e!=nil{return e}
    key:=spoolKey(d);dir:=filepath.Join(s.root,key)
    v,e:=s.inspect(dir,key);if e!=nil{return e}
    if v.Descriptor!=d{return ErrConflict}
    payload:=filepath.Join(dir,"payload")
    var removed int64
    if info,e:=os.Lstat(payload);e==nil{removed=info.Size()}else if !errors.Is(e,os.ErrNotExist){return e}
    s.dirty=true
    var receiptDelta int64
    if v.Receipt==nil{
        b,e:=json.Marshal(r);if e!=nil{return e}
        receiptDelta=int64(len(b)-metadataLimit)
        tmp:=filepath.Join(dir,".receipt.tmp")
        if e=os.Remove(tmp);e!=nil&&!errors.Is(e,os.ErrNotExist){return e}
        if e=writeNew(tmp,b);e!=nil{return e}
        if e=os.Rename(tmp,filepath.Join(dir,"receipt.json"));e!=nil{return e}
        v.Receipt=&r
    }
    if e=syncDir(dir);e!=nil{return e}
    if e=os.Remove(payload);e!=nil&&!errors.Is(e,os.ErrNotExist){return e}
    if e=syncDir(dir);e!=nil{return e}
    s.entries[key]=v;s.charged+=receiptDelta-removed;s.dirty=false;return nil
}
