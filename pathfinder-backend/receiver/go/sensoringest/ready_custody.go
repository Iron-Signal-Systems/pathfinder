package sensoringest

// Receiver-owned durable raw custody. Payload is persisted once as NDJSON;
// metadata is separate. A READY name is published only after both payload
// and receipt have been synced. The reader must have read-only access.
import (
    "bytes"
    "crypto/sha256"
    "encoding/hex"
    "encoding/json"
    "errors"
    "fmt"
    "io"
    "os"
    "path/filepath"
    "sync"
    "time"
    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
)

const ReadyFormat = "pathfinder-receiver-ready-v1"

type ReadyReceipt struct {
    Format string `json:"format"`
    CustodyReceipt
    SchemaVersion string `json:"schema_version"`
    PayloadBytes int `json:"payload_bytes"`
    PreservedAt time.Time `json:"preserved_at"`
    FirstObservedAt time.Time `json:"first_observed_at,omitzero"`
    LastObservedAt time.Time `json:"last_observed_at,omitzero"`
}

// HasObservedRange identifies a receiver-derived summary. Historical receipts
// omit both fields and retain their original digest and replay semantics.
func(r ReadyReceipt) HasObservedRange() bool {return !r.FirstObservedAt.IsZero()&&!r.LastObservedAt.IsZero()}
func(r ReadyReceipt) validObservedRange() bool {
 return (r.FirstObservedAt.IsZero()&&r.LastObservedAt.IsZero())||(r.HasObservedRange()&&!r.LastObservedAt.Before(r.FirstObservedAt))
}
func compatibleObservedRange(a,b ReadyReceipt)bool{
 return a.validObservedRange()&&b.validObservedRange()&&(!a.HasObservedRange()||!b.HasObservedRange()||(a.FirstObservedAt.Equal(b.FirstObservedAt)&&a.LastObservedAt.Equal(b.LastObservedAt)))
}

// ReadyHintFilename is an advisory append-only publication index. It is
// never a custody record or acceptance proof; readers reconcile READY
// objects even if this file is absent, incomplete, or unavailable.
const ReadyHintFilename = "ready-hints.log"

type ReadyCustody struct {
    directory string
    allowV6 bool
    allowV7 bool
    hintMu sync.Mutex
    hintFailed bool
    retireMu sync.RWMutex
    retirement bool
    wirelessCandidate bool
    wirelessAdmission bool
    tiered *TieredRetirementConfig
    correlation *CorrelationRetirementConfig
}

// Provision the directory with receiver ownership and a dedicated reader
// group. Do not create or change permissions on an existing trust root.
func OpenReadyCustody(directory string)(*ReadyCustody,error){
    if !filepath.IsAbs(directory)||filepath.Clean(directory)!=directory{return nil,errors.New("ready custody: canonical absolute directory required")}
    info,err:=os.Lstat(directory);if err!=nil{return nil,err}
    if !info.IsDir()||info.Mode()&os.ModeSymlink!=0||info.Mode().Perm()!=0750{return nil,errors.New("ready custody: receiver-owned directory must have mode 0750")}
    if _,e:=os.Lstat(filepath.Join(directory,wirelessCandidateMarker));e==nil{return nil,ErrUnsupported}else if !errors.Is(e,os.ErrNotExist){return nil,e}
    return &ReadyCustody{directory:directory},nil
}

// OpenReadyCustodyV6 is an explicit development admission gate. Only
// use a dedicated isolated READY directory, not the RP1/live namespace.
func OpenReadyCustodyV6(directory string)(*ReadyCustody,error){
 s,err:=OpenReadyCustody(directory);if err!=nil{return nil,err}
 s.allowV6=true
 return s,nil
}

// OpenReadyCustodyV7 permits V7 only on the bounded streaming bulk path.
func OpenReadyCustodyV7(directory string)(*ReadyCustody,error){
 s,err:=OpenReadyCustodyV6(directory);if err!=nil{return nil,err}
 s.allowV7=true
 return s,nil
}

func ReadyKey(sensor string,stream Stream,batch string)(string,error){
    if !safeIdentity.MatchString(sensor)||!safeIdentity.MatchString(batch){return "",ErrInvalidBatch}
    switch stream{case Observations,Conntrack,Identity,Health:default:if !bulk.IsWirelessStream(string(stream)){return "",ErrUnsupported}}
    h:=sha256.Sum256([]byte(ReadyFormat+"\x00"+sensor+"\x00"+string(stream)+"\x00"+batch))
    return hex.EncodeToString(h[:]),nil
}

// Publish a fully written immutable file without replacing another
// receiver worker's existing object. Group permissions never allow writes.
func readyLink(root,dest string,data []byte)(bool,error){
    f,err:=os.CreateTemp(root,".pending-ready-");if err!=nil{return false,err}
    defer os.Remove(f.Name())
    if err=f.Chmod(0440);err!=nil{f.Close();return false,err}
    if _,err=f.Write(data);err!=nil{f.Close();return false,err}
    if err=f.Sync();err!=nil{f.Close();return false,err}
    if err=f.Close();err!=nil{return false,err}
    if err=os.Link(f.Name(),dest);err!=nil{if errors.Is(err,os.ErrExist){return false,nil};return false,err}
    return true,nil
}

func readReadyFile(path string,max int64)([]byte,error){
    before,err:=os.Lstat(path);if err!=nil{return nil,err}
    if !before.Mode().IsRegular()||before.Mode().Perm()!=0440||before.Size()<1||before.Size()>max{return nil,ErrCustodyCorrupt}
    f,err:=os.Open(path);if err!=nil{return nil,err};defer f.Close()
    info,err:=f.Stat();if err!=nil{return nil,err}
    if !os.SameFile(before,info){return nil,ErrCustodyCorrupt}
    // Size was checked before allocation. Avoid ReadAll growth and copies
    // for the receiver-to-A handoff. Detect trailing bytes or truncation.
    raw:=make([]byte,int(before.Size()))
    if _,err=io.ReadFull(f,raw);err!=nil{return nil,ErrCustodyCorrupt}
    var extra [1]byte
    if n,e:=io.ReadFull(f,extra[:]);n!=0||e!=io.EOF{return nil,ErrCustodyCorrupt}
    after,err:=f.Stat();if err!=nil{return nil,err}
    if int64(len(raw))!=before.Size()||after.Size()!=before.Size()||!after.ModTime().Equal(before.ModTime()){return nil,ErrCustodyCorrupt}
    return raw,nil
}

func (s *ReadyCustody) Preserve(batch Batch)(CustodyReceipt,error){
    return s.preserve(batch,"",0)
}

// PreservePinned verifies the independently pinned original before publishing
// any custody object. The receiver owns the payload throughout this call.
// No caller-supplied digest can bypass hashing or wire validation.
func (s *ReadyCustody) PreservePinned(batch Batch,expectedSHA string,expectedCount int)(CustodyReceipt,error){
    decoded,err:=hex.DecodeString(expectedSHA)
    if err!=nil||len(decoded)!=sha256.Size||hex.EncodeToString(decoded)!=expectedSHA||expectedCount<1||expectedCount>MaxBatchRecords{return CustodyReceipt{},ErrInvalidBatch}
    return s.preserve(batch,expectedSHA,expectedCount)
}

func (s *ReadyCustody) prepareReady(batch Batch,expectedSHA string,expectedCount int)(pendingReady,error){
    var zero pendingReady
    if s==nil{return zero,errors.New("ready custody not configured")}
    if s.wirelessCandidate{return zero,ErrUnsupported}
    if s.correlation!=nil&&batch.Stream==Observations{return zero,ErrUnsupported} // retained observations use V7 streaming bulk only
    key,err:=ReadyKey(batch.SensorID,batch.Stream,batch.BatchID);if err!=nil{return zero,err}
    if len(batch.Payload)==0||len(batch.Payload)>MaxBatchBytes||batch.Payload[len(batch.Payload)-1]!='\n'{return zero,ErrInvalidBatch}
    count,err:=validateBatchProfile(batch,s.allowV6);if err!=nil{return zero,err}
    sum:=sha256.Sum256(batch.Payload)
    digest:=hex.EncodeToString(sum[:])
    if expectedSHA!=""&&(digest!=expectedSHA||count!=expectedCount){return zero,fmt.Errorf("%w: original differs from source pin",ErrInvalidBatch)}
    r:=ReadyReceipt{Format:ReadyFormat,CustodyReceipt:CustodyReceipt{SensorID:batch.SensorID,Stream:batch.Stream,BatchID:batch.BatchID,SHA256:digest,RecordCount:count},SchemaVersion:batch.SchemaVersion,PayloadBytes:len(batch.Payload),PreservedAt:time.Now().UTC()}
    return s.finishReady(key,r,func(payload string)(bool,error){
        created,err:=readyLink(s.directory,payload,batch.Payload);if err!=nil{return false,err}
        if !created{
            prior,e:=readReadyFile(payload,MaxBatchBytes);if e!=nil{return false,e}
            if !bytes.Equal(prior,batch.Payload){return false,ErrBatchConflict}
        }
        return created,nil
    })
}

// Both raw and streamed inputs must prove the original before invoking
// this shared receipt/publication boundary.
func(s *ReadyCustody) finishReady(key string,r ReadyReceipt,link func(string)(bool,error))(pendingReady,error){
    var zero pendingReady
    if s.retirement{
        prior,e:=ReadRetiredReceipt(s.directory,key)
        if e==nil{
            if prior.SensorID!=r.SensorID||prior.Stream!=r.Stream||prior.BatchID!=r.BatchID||prior.SchemaVersion!=r.SchemaVersion||prior.SHA256!=r.SHA256||prior.RecordCount!=r.RecordCount||prior.PayloadBytes!=r.PayloadBytes||!compatibleObservedRange(prior,r){return zero,ErrBatchConflict}
            return pendingReady{key:key,receipt:prior.CustodyReceipt,retired:true},nil
        }
        if !errors.Is(e,os.ErrNotExist){return zero,e}
    }
    payload:=filepath.Join(s.directory,key+".ndjson")
    receipt:=filepath.Join(s.directory,key+".receipt.json")
    created,err:=link(payload);if err!=nil{return zero,err}
    data,err:=json.Marshal(r);if err!=nil{return zero,err}
    receiptCreated,err:=readyLink(s.directory,receipt,data);if err!=nil{return zero,err}
    // The fresh path already owns the synced receipt. Only replay/races
    // require a second metadata read to reconcile the winning receipt.
    previous,p:=data,r
    if !receiptCreated{
        previous,err=readReadyFile(receipt,64<<10);if err!=nil{return zero,err}
        if err=json.Unmarshal(previous,&p);err!=nil{return zero,ErrCustodyCorrupt}
    }
    if p.Format!=r.Format||p.SensorID!=r.SensorID||p.Stream!=r.Stream||p.BatchID!=r.BatchID||p.SchemaVersion!=r.SchemaVersion||p.SHA256!=r.SHA256||p.RecordCount!=r.RecordCount||p.PayloadBytes!=r.PayloadBytes||p.PreservedAt.IsZero()||p.AlreadyPreserved||!compatibleObservedRange(p,r){return zero,ErrCustodyCorrupt}
    return pendingReady{key:key,receipt:p.CustodyReceipt,previous:previous,created:created},nil
}

type pendingReady struct {
    key string
    receipt CustodyReceipt
    previous []byte
    created bool
    retired bool
}

// Each underlying payload/receipt file has already been fsynced before
// linking. One directory barrier makes all their names durable; a second
// makes the READY names durable. No READY name precedes the first barrier.
func(s *ReadyCustody) publishReadyGroup(group []pendingReady)([]CustodyReceipt,error){
    if len(group)==0{return nil,nil}
    if err:=syncDirectory(s.directory);err!=nil{return nil,err}
    for _,p:=range group{
        if p.retired{continue}
        receipt:=filepath.Join(s.directory,p.key+".receipt.json")
        ready:=filepath.Join(s.directory,p.key+".ready.json")
        err:=os.Link(receipt,ready)
        if err!=nil&&!errors.Is(err,os.ErrExist){return nil,err}
        if errors.Is(err,os.ErrExist){
            prior,e:=readReadyFile(ready,64<<10);if e!=nil{return nil,e}
            if !bytes.Equal(prior,p.previous){return nil,ErrCustodyCorrupt}
        }
    }
    if err:=syncDirectory(s.directory);err!=nil{return nil,err}
    receipts:=make([]CustodyReceipt,0,len(group))
    for _,p:=range group{
        r:=p.receipt;r.AlreadyPreserved=!p.created
        receipts=append(receipts,r)
        if !p.retired{s.publishHint(p.key)}
    }
    return receipts,nil
}

func(s *ReadyCustody) preserve(batch Batch,expectedSHA string,expectedCount int)(CustodyReceipt,error){
    if s==nil{return CustodyReceipt{},ErrInvalidBatch}
    s.retireMu.RLock();defer s.retireMu.RUnlock()
    p,err:=s.prepareReady(batch,expectedSHA,expectedCount)
    if err!=nil{return CustodyReceipt{},err}
    receipts,err:=s.publishReadyGroup([]pendingReady{p})
    if err!=nil{return CustodyReceipt{},err}
    return receipts[0],nil
}

// ReadReady is the shared C1 read boundary. READY is not an SQL receipt.
// Validate metadata and raw payload SHA before handing bytes to projection.
// No decompression or JSONL decoding is performed here.
func ReadReadyReceipt(directory,key string)(ReadyReceipt,error){
    var r ReadyReceipt
    if !filepath.IsAbs(directory)||filepath.Clean(directory)!=directory||len(key)!=64{return r,ErrInvalidBatch}
    decoded,err:=hex.DecodeString(key);if err!=nil||hex.EncodeToString(decoded)!=key{return r,ErrInvalidBatch}
    return readReceiptAt(filepath.Join(directory,key+".ready.json"),key)
}
func readReceiptAt(path,key string)(ReadyReceipt,error){
    var r ReadyReceipt
    raw,err:=readReadyFile(path,64<<10);if err!=nil{return r,err}
    dec:=json.NewDecoder(bytes.NewReader(raw));dec.DisallowUnknownFields()
    if err=dec.Decode(&r);err!=nil{return r,ErrCustodyCorrupt}
    var extra any;if err=dec.Decode(&extra);err!=io.EOF{return r,ErrCustodyCorrupt}
    expected,err:=ReadyKey(r.SensorID,r.Stream,r.BatchID)
    if err!=nil||key!=expected||r.Format!=ReadyFormat||r.AlreadyPreserved||r.PreservedAt.IsZero()||r.RecordCount<1||r.RecordCount>bulk.MaxMemberRecords||r.PayloadBytes<1||r.PayloadBytes>bulk.MaxMemberBytes||!r.validObservedRange(){return r,ErrCustodyCorrupt}
    if bulk.IsWirelessStream(string(r.Stream))&& (r.SchemaVersion!="1"||!r.HasObservedRange()){return r,ErrCustodyCorrupt}
    return r,nil
}

// ReadReady additionally validates the uncompressed payload. B uses only
// ReadReadyReceipt, never this data-reading path.
func ReadReady(directory,key string)(ReadyReceipt,[]byte,error){
    r,err:=ReadReadyReceipt(directory,key);if err!=nil{return r,nil,err}
    if r.RecordCount>MaxBatchRecords||r.PayloadBytes>MaxBatchBytes{return r,nil,ErrInvalidBatch}
    body,err:=readReadyFile(filepath.Join(directory,key+".ndjson"),MaxBatchBytes);if err!=nil{return r,nil,err}
    h:=sha256.Sum256(body)
    if len(body)!=r.PayloadBytes||hex.EncodeToString(h[:])!=r.SHA256||body[len(body)-1]!='\n'{return r,nil,fmt.Errorf("%w: READY payload mismatch",ErrCustodyCorrupt)}
    return r,body,nil
}


// Hints occur AFTER both durability barriers. No additional fsync is
// necessary: loss of a hint cannot lose evidence or authorize a commit.
// Serialize only the tiny append, never payload validation or custody I/O.
func(s *ReadyCustody)publishHint(key string){
    s.hintMu.Lock();defer s.hintMu.Unlock()
    if s.hintFailed{return}
    path:=filepath.Join(s.directory,ReadyHintFilename)
    f,err:=os.OpenFile(path,os.O_WRONLY|os.O_APPEND|os.O_CREATE|os.O_EXCL,0640)
    if err==nil{
        err=f.Chmod(0640)
    }else if errors.Is(err,os.ErrExist){
        info,e:=os.Lstat(path)
        if e!=nil||!info.Mode().IsRegular()||info.Mode().Perm()!=0640{err=ErrCustodyCorrupt}else{
            f,err=os.OpenFile(path,os.O_WRONLY|os.O_APPEND,0)
            if err==nil{opened,e:=f.Stat();if e!=nil||!os.SameFile(info,opened){err=ErrCustodyCorrupt}}
        }
    }
    if err==nil{var n int;n,err=io.WriteString(f,key+"\n");if err==nil&&n!=65{err=io.ErrShortWrite}}
    if f!=nil{if e:=f.Close();err==nil{err=e}}
    if err!=nil{
        s.hintFailed=true
        // Custody remains successful; A falls back to durable discovery.
        fmt.Fprintf(os.Stderr,"PATHFINDER_RECEIVER_HINT_UNAVAILABLE err=%v\n",err)
    }
}

 // OpenReadyCustodyV7Wireless is an explicit mixed-stream profile. The
 // operator must install matching A/B, retention and schema before use.
 func OpenReadyCustodyV7Wireless(directory string)(*ReadyCustody,error){
  s,e:=OpenReadyCustodyV7(directory);if e!=nil{return nil,e};s.wirelessAdmission=true;return s,nil
 }
 func(s *ReadyCustody) WirelessAdmissionEnabled()bool{return s!=nil&&s.wirelessAdmission&&s.retirement}
