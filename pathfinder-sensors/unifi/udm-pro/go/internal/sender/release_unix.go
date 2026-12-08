//go:build linux || freebsd || darwin

package sender

import (
 "bytes"
 "context"
 "encoding/binary"
 "encoding/json"
 "errors"
 "fmt"
 "math"
 "os"
 "path/filepath"
 "sort"
 "strings"
 "syscall"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wireless"
)

var ErrSpoolCapacity=errors.New("sender: producer release spool capacity exhausted")

// ReleaseSpool contains only immutable, complete bounded releases belonging
// to one sensor and stream. Producer and sender processes may open the same
// spool. A short per-operation flock serializes publication and reclamation;
// a separate lane lock excludes concurrent handoffs. No age-based eviction.
// Active collection/rollover storage is not included in this prototype.
type ReleaseSpool struct{
 root,sensor,stream,version string
 limit int64
 budget *VolumeBudget
}
type Release struct{
 SensorID string `json:"sensor_id"`
 Stream string `json:"stream"`
 SchemaVersion string `json:"schema_version"`
 BatchID string `json:"batch_id"`
 PayloadSHA256 string `json:"payload_sha256"`
 PayloadBytes int `json:"payload_bytes"`
 RecordCount int `json:"record_count"`
}
func(r Release) descriptor()Descriptor{
 return Descriptor{SensorID:r.SensorID,Stream:r.Stream,SchemaVersion:r.SchemaVersion,BatchID:r.BatchID,
 PayloadSHA256:r.PayloadSHA256,PayloadBytes:r.PayloadBytes,RecordCount:r.RecordCount,
 Encoding:"identity",EncodedSHA256:r.PayloadSHA256,EncodedBytes:r.PayloadBytes}
}
func(r Release) matches(d Descriptor)bool{
 return r.SensorID==d.SensorID&&r.Stream==d.Stream&&r.SchemaVersion==d.SchemaVersion&&
 r.BatchID==d.BatchID&&r.PayloadSHA256==d.PayloadSHA256&&r.PayloadBytes==d.PayloadBytes&&r.RecordCount==d.RecordCount
}
func releaseFacts(sensor,stream,version,id string,raw []byte)(Release,error){
 r:=Release{SensorID:sensor,Stream:stream,SchemaVersion:version,BatchID:id,
 PayloadSHA256:digest(raw),PayloadBytes:len(raw),RecordCount:bytes.Count(raw,[]byte{'\n'})}
 if len(raw)>MaxBatchBytes||r.RecordCount>MaxBatchRecords{return Release{},ErrConflict}
 if err:=r.descriptor().validate();err!=nil{return Release{},err}
 if raw[len(raw)-1]!='\n'{return Release{},errors.New("sender: incomplete release")}
 start:=0
 for i,b:=range raw{
  if b=='\n'{
   original:=raw[start:i];line:=bytes.TrimSpace(original);start=i+1
   if wirelessLocal(stream,version){
    if err:=validateWirelessLine(sensor,stream,original);err!=nil{return Release{},err}
   }
   if len(line)==0||line[0]!='{'||!json.Valid(line){return Release{},errors.New("sender: malformed release record")}
  }
 }
 return r,nil
}
func validateWirelessLine(sensor,stream string,line []byte)error{
 switch stream{
 case wireless.WiFiStream:
  r,err:=wireless.DecodeWiFi(line);if err!=nil{return err};if r.SensorID!=sensor{return ErrConflict}
 case wireless.BluetoothStream:
  r,err:=wireless.DecodeBluetooth(line);if err!=nil{return err};if r.SensorID!=sensor{return ErrConflict}
 default:return ErrConflict
 }
 return nil
}
func OpenReleaseSpool(root,sensor,stream,version string,limit int64)(*ReleaseSpool,error){return OpenReleaseSpoolWithBudget(root,sensor,stream,version,limit,nil)}
func OpenReleaseSpoolWithBudget(root,sensor,stream,version string,limit int64,budget *VolumeBudget)(*ReleaseSpool,error){
 if !filepath.IsAbs(root)||filepath.Clean(root)!=root||!identity.MatchString(sensor)||!supportedLocal(stream,version)||limit<=poolMetaLimit{
  return nil,errors.New("sender: invalid release spool configuration")
 }
 if err:=os.MkdirAll(root,0700);err!=nil{return nil,err}
 info,err:=os.Lstat(root);if err!=nil{return nil,err}
 if !info.IsDir()||info.Mode().Perm()&0077!=0{return nil,errors.New("sender: release spool requires private real directory")}
 if err:=budget.checkRoot(root);err!=nil{return nil,err}
 s:=&ReleaseSpool{root:root,sensor:sensor,stream:stream,version:version,limit:limit,budget:budget}
 lock,err:=s.lock(".release-lock",false);if err!=nil{return nil,err}
 defer lock.Close()
 // Bind the lane configuration durably; a different stream or sensor may
 // not accidentally reuse an existing directory. Capacity is configurable.
 binding:=[]byte(sensor+"\n"+stream+"\n"+version+"\n")
 path:=filepath.Join(root,".lane")
 prior,err:=readBounded(path,1024)
 if errors.Is(err,os.ErrNotExist){
  if err=(&Pool{root:root}).publish(path,binding);err!=nil{return nil,err}
 }else if err!=nil{return nil,err}else if !bytes.Equal(prior,binding){return nil,ErrConflict}
 // Temporary files cannot be owned by an active publisher under this lock.
 entries,err:=os.ReadDir(root);if err!=nil{return nil,err}
 for _,e:=range entries{
  if strings.HasPrefix(e.Name(),".pending-"){
   i,err:=e.Info();if err!=nil{return nil,err}
   if !i.Mode().IsRegular(){return nil,errors.New("sender: unsafe release temporary")}
   if err=os.Remove(filepath.Join(root,e.Name()));err!=nil{return nil,err}
  }
 }
 if err=(&Pool{root:root}).syncDir();err!=nil{return nil,err}
 return s,nil
}
func(s *ReleaseSpool) lock(name string,nonblock bool)(*os.File,error){
 f,err:=os.OpenFile(filepath.Join(s.root,name),os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW,0600)
 if err!=nil{return nil,err}
 info,err:=f.Stat()
 if err!=nil||!info.Mode().IsRegular(){f.Close();return nil,errors.New("sender: invalid release lock")}
 flags:=syscall.LOCK_EX;if nonblock{flags|=syscall.LOCK_NB}
 if err=syscall.Flock(int(f.Fd()),flags);err!=nil{f.Close();return nil,err}
 return f,nil
}
func(s *ReleaseSpool) path(key string)string{return filepath.Join(s.root,key+".release")}
func(s *ReleaseSpool) readRelease(key string)(Release,[]byte,error){
 var r Release
 if !validDigest(key){return r,nil,ErrConflict}
 b,err:=readBounded(s.path(key),MaxBatchBytes+poolMetaLimit+4);if err!=nil{return r,nil,err}
 if len(b)<4{return r,nil,errors.New("sender: short release")}
 n:=int(binary.BigEndian.Uint32(b))
 if n<1||n>poolMetaLimit||n>len(b)-4{return r,nil,errors.New("sender: invalid release header")}
 if err=strictJSON(b[4:4+n],&r);err!=nil{return r,nil,err}
 raw:=b[4+n:]
 if r.descriptor().validate()!=nil||len(raw)!=r.PayloadBytes||r.SensorID!=s.sensor||r.Stream!=s.stream||r.SchemaVersion!=s.version||batchKey(r.descriptor())!=key{return r,nil,ErrConflict}
 return r,raw,nil
}
func(s *ReleaseSpool) load(key string)(Release,[]byte,error){
 r,raw,err:=s.readRelease(key);if err!=nil{return r,nil,err}
 got,err:=releaseFacts(r.SensorID,r.Stream,r.SchemaVersion,r.BatchID,raw)
 if err!=nil{return r,nil,err}
 if got!=r{return r,nil,ErrConflict}
 return r,raw,nil
}
func(s *ReleaseSpool) keysAndUsed()([]string,int64,error){return s.scanReleases(true)}
// Publication only needs a byte count, not a sorted backlog snapshot.
func(s *ReleaseSpool) scanReleases(ordered bool)([]string,int64,error){
 entries,err:=os.ReadDir(s.root);if err!=nil{return nil,0,err}
 var used int64;var keys []string
 times:=map[string]int64{}
 for _,e:=range entries{
  name:=e.Name()
  if name==".release-lock"||name==".handoff-lock"||name==".lane"||name==originName{continue}
  info,err:=e.Info();if err!=nil{return nil,0,err}
  if !info.Mode().IsRegular()||info.Size()<0{return nil,0,errors.New("sender: unsafe release entry")}
  if strings.HasSuffix(name,".release")&&validDigest(strings.TrimSuffix(name,".release")){
   if ordered{key:=strings.TrimSuffix(name,".release");keys=append(keys,key);times[key]=info.ModTime().UnixNano()}
  }else if !strings.HasPrefix(name,".pending-"){return nil,0,fmt.Errorf("sender: unknown release entry %q",name)}
  if info.Size()>math.MaxInt64-used{return nil,0,errors.New("sender: release accounting overflow")}
  used+=info.Size()
 }
 if ordered{sort.Slice(keys,func(i,j int)bool{if times[keys[i]]==times[keys[j]]{return keys[i]<keys[j]};return times[keys[i]]<times[keys[j]]})}
 return keys,used,nil
}
// Publish assigns no new identity: the producer must persist and reuse its
// original batch ID across restart. Identical content with distinct batch IDs
// remains distinct evidence. A successful call proves durable publication.
func(s *ReleaseSpool) Publish(id string,raw []byte)(Release,error){return s.publishRelease(id,raw,false)}
func(s *ReleaseSpool) publishRelease(id string,raw []byte,managed bool)(Release,error){return s.publishReleaseWithAdmission(id,raw,managed,nil)}

// releaseAdmission belongs only to an exclusive managed ActiveWriter, not
// a shared ReleaseSpool or arbitrary-ID caller. While that writer owns the
// origin, peers may retire releases but cannot publish new ones. The bound
// may overestimate usage; it never grants credit for unobserved deletion.
type releaseAdmission struct{upper int64;valid bool}
func(s *ReleaseSpool) publishReleaseWithAdmission(id string,raw []byte,managed bool,admission *releaseAdmission)(Release,error){
 r,err:=releaseFacts(s.sensor,s.stream,s.version,id,raw);if err!=nil{return Release{},err}
 header,err:=json.Marshal(r);if err!=nil{return Release{},err}
 if len(header)>poolMetaLimit{return Release{},errors.New("sender: oversized release metadata")}
 artifact:=make([]byte,4+len(header)+len(raw))
 binary.BigEndian.PutUint32(artifact,uint32(len(header)));copy(artifact[4:],header);copy(artifact[4+len(header):],raw)
 lock,err:=s.lock(".release-lock",false);if err!=nil{return Release{},err};defer lock.Close()
 o,originErr:=s.readOrigin()
 if originErr==nil{
  if !managed||id!=o.id()||o.Closed==o.Allocated{return Release{},ErrConflict}
 }else if !errors.Is(originErr,os.ErrNotExist){return Release{},originErr}else if managed{return Release{},ErrConflict}
 key:=batchKey(r.descriptor())
 if old,b,e:=s.load(key);e==nil{
  if old!=r||!bytes.Equal(b,raw){return Release{},ErrConflict}
  return r,(&Pool{root:s.root}).syncDir()
 }else if !errors.Is(e,os.ErrNotExist){return Release{},e}
 if !managed{admission=nil}
 need:=int64(len(artifact))
 var used int64
 if admission!=nil&&admission.valid&&admission.upper<=s.limit&&need<=s.limit-admission.upper{
  used=admission.upper
 }else{
  _,used,err=s.scanReleases(false);if err!=nil{if admission!=nil{admission.valid=false};return Release{},err}
  if admission!=nil{admission.upper=used;admission.valid=true}
 }
 if used>s.limit||need>s.limit-used{return Release{},ErrSpoolCapacity}
 if err=s.budget.write(s.root,uint64(len(artifact)),false,func()error{return (&Pool{root:s.root}).publish(s.path(key),artifact)});err!=nil{
  if admission!=nil{admission.valid=false}
  return Release{},err
 }
 if admission!=nil{admission.upper=used+need}
 return r,nil
}
// existingRelease proves an earlier durable stage or settlement before any
// new compression. A restart must not recompress or change an existing ID.
func(p *Pool) existingRelease(r Release)(bool,error){
 p.mu.Lock();defer p.mu.Unlock()
 if p.lock==nil{return false,errors.New("sender: closed pool")}
 key:=batchKey(r.descriptor())
 if ack,err:=p.receipt(key);err==nil{
  if !r.matches(ack.Descriptor){return false,ErrConflict}
  return true,p.syncDir()
 }else if !errors.Is(err,os.ErrNotExist){return false,err}
 if d,b,err:=p.readArtifact(key);err==nil{
  if !r.matches(d){return false,ErrConflict}
  if err=ValidateArtifact(d,b);err!=nil{return false,err}
  return true,p.syncDir()
 }else if !errors.Is(err,os.ErrNotExist){return false,err}
 return false,nil
}
// Handoff snapshots one lane's released membership. It never holds the
// publication lock during compression or network delivery. On failure,
// the source remains; other lanes may run independently.
func(s *ReleaseSpool) Handoff(p *Pool,max int)(int,error){return s.handoffContext(context.Background(),p,max)}
func(s *ReleaseSpool) handoffContext(ctx context.Context,p *Pool,max int)(int,error){
 if p==nil||max<1{return 0,errors.New("sender: invalid handoff")}
 if s.root==p.root{return 0,errors.New("sender: release and delivery roots must differ")}
 if (s.budget==nil)!=(p.budget==nil)||s.budget!=nil&&s.budget.dev==p.budget.dev&&!sameBudget(s.budget,p.budget){return 0,errors.New("sender: inconsistent handoff volume authority")}
 lane,err:=s.lock(".handoff-lock",true);if err!=nil{return 0,err};defer lane.Close()
 lock,err:=s.lock(".release-lock",false);if err!=nil{return 0,err}
 keys,_,err:=s.keysAndUsed();lock.Close();if err!=nil{return 0,err}
 if len(keys)>max{keys=keys[:max]}
 moved:=0
 for _,key:=range keys{
  // Finish only the admitted member, never the entire snapshot, on stop.
  if ctx.Err()!=nil{return moved,nil}
  r,raw,err:=s.load(key);if err!=nil{return moved,err}
  exists,err:=p.existingRelease(r);if err!=nil{return moved,err}
  if !exists{
   d,encoded,err:=Seal(r.SensorID,r.Stream,r.SchemaVersion,r.BatchID,raw);if err!=nil{return moved,err}
   if !r.matches(d){return moved,ErrConflict}
   if _,err=p.Stage(d,encoded);err!=nil{return moved,err}
  }
  // Exact source identity is rechecked under the release lock, then only
  // that file is removed. Sender custody or durable receiver ACK survives.
  lock,err:=s.lock(".release-lock",false);if err!=nil{return moved,err}
  // Exact descriptor and byte equality against the already fully verified
  // source is sufficient; do not reparse or rehash every JSON record.
  current,b,err:=s.readRelease(key)
  if err==nil&&(current!=r||!bytes.Equal(b,raw)){err=ErrConflict}
  if err==nil{err=os.Remove(s.path(key))}
  if err==nil{err=(&Pool{root:s.root}).syncDir()}
  lock.Close()
  if err!=nil{return moved,err}
  moved++
 }
 return moved,nil
}
