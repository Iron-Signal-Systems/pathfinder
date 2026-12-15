//go:build linux || freebsd || darwin

package sender

import (
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "os"
 "path/filepath"
 "sort"
 "strings"
 "sync"
 "syscall"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
)

// A container owns exactly one ACK, including its complete original
// manifest and the authenticated receiver roster. The absolute limit
// bounds parsing; logical admission reserves only the exact maximum ACK
// for that particular manifest (false is longer than true in JSON).
const containerACKLimit = bulk.MaxManifestBytes + bulk.MaxResponseBytes + 1024

type containerACK struct {
 Manifest bulk.Manifest
 Response bulk.Response
 // LegacyReceipts marks a roster assembled from previously persisted
 // individual authenticated receipts, not a new aggregate HTTP response.
 LegacyReceipts bool `json:",omitempty"`
}

type containerMember struct {
 d Descriptor
 id string
 offset int64
}

// ContainerPool is the exclusive durable container custody owner. The
// same .lock name as the legacy pool prevents concurrent format owners.
// Publication is serialized separately from metadata/settlement; no
// network request or compression holds the accounting mutex.
type ContainerPool struct {
 mu sync.Mutex
 publishMu sync.Mutex
 root,sensor string
 observationVersion string
 wirelessAdmission bool
 limit,wireLimit int64
 budget *VolumeBudget
 lock *os.File
 running bool
 fault error
 compactAfter string
 used,reserved int64
 stagedWireBytes uint64 // new durable publications since pool open, not replay
 pending map[string]DurableContainer
 members map[string]containerMember
 acks map[string]containerACK
 acknowledged map[string]Descriptor
}

// OpenContainerPool intentionally rejects legacy .batch/.ack objects.
// A separate explicit migration transaction must move existing custody
// before runtime can switch. Never silently adopt an unknown format.
func OpenContainerPool(root string,limit,wireLimit int64,budget *VolumeBudget,sensor string)(*ContainerPool,error){return openContainerPool(root,limit,wireLimit,budget,sensor,false)}
func openContainerPool(root string,limit,wireLimit int64,budget *VolumeBudget,sensor string,migrating bool)(*ContainerPool,error){
 return openVersionedContainerPool(root,limit,wireLimit,budget,sensor,ManagedObservationVersion,migrating)
}
// OpenVersionedContainerPool isolates candidate V7 from V6 custody.
func OpenVersionedContainerPool(root string,limit,wireLimit int64,budget *VolumeBudget,sensor,version string,wireless ...bool)(*ContainerPool,error){
 return openVersionedContainerPool(root,limit,wireLimit,budget,sensor,version,false,wireless...)
}
func openVersionedContainerPool(root string,limit,wireLimit int64,budget *VolumeBudget,sensor,version string,migrating bool,wireless ...bool)(*ContainerPool,error){
 if len(wireless)>1||len(wireless)==1&&wireless[0]&&(migrating||version!=CandidateObservationVersion){return nil,ErrConflict}
 if version!=ManagedObservationVersion&&version!=CandidateObservationVersion{return nil,ErrConflict}
 if !filepath.IsAbs(root)||filepath.Clean(root)!=root||limit<=containerACKLimit||wireLimit<1||wireLimit>bulk.MaxWireBytes||!identity.MatchString(sensor){return nil,ErrConflict}
 if err:=os.MkdirAll(root,0700);err!=nil{return nil,err}
 info,err:=os.Lstat(root);if err!=nil{return nil,err}
 if !info.IsDir()||info.Mode().Perm()&0077!=0{return nil,ErrConflict}
 if err=budget.checkRoot(root);err!=nil{return nil,err}
 lock,err:=os.OpenFile(filepath.Join(root,".lock"),os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW,0600);if err!=nil{return nil,err}
 if err=syscall.Flock(int(lock.Fd()),syscall.LOCK_EX|syscall.LOCK_NB);err!=nil{lock.Close();return nil,err}
 p:=&ContainerPool{root:root,sensor:sensor,observationVersion:version,wirelessAdmission:len(wireless)==1&&wireless[0],limit:limit,wireLimit:wireLimit,budget:budget,lock:lock,pending:map[string]DurableContainer{},members:map[string]containerMember{},acks:map[string]containerACK{},acknowledged:map[string]Descriptor{}}
 if err=p.recover(migrating);err!=nil{lock.Close();return nil,err}
 return p,nil
}

func(p *ContainerPool) Close()error{
 p.publishMu.Lock();defer p.publishMu.Unlock()
 p.mu.Lock();defer p.mu.Unlock()
 if p.lock==nil{return nil}
 if p.running{return errors.New("sender: stop container service before closing pool")}
 err:=p.lock.Close();p.lock=nil;return err
}
func(p *ContainerPool) valid()error{
 if p.lock==nil{return errors.New("sender: closed container pool")}
 return p.fault
}
func(p *ContainerPool) managed(d Descriptor)bool{
 return d.validate()==nil&&(!wirelessLocal(d.Stream,d.SchemaVersion)||p.wirelessAdmission)&&d.SensorID==p.sensor&&(d.Stream!="observations"||d.SchemaVersion==p.observationVersion)
}
func(p *ContainerPool) ackPath(id string)string{return filepath.Join(p.root,id+".bulk-ack")}
func(p *ContainerPool) syncDir()error{return (&Pool{root:p.root}).syncDir()}
// The receipt roster is fixed by ValidateResponse. Only AlreadyPreserved
// can vary, and its false encoding is the longest. No physical or logical
// settlement reservation is relaxed; derive it from the admitted manifest.
// Reopening legacy containers automatically recalculates the same charge.
func containerACKReserve(plan bulk.Plan)int64{
 r:=bulk.Response{Status:"preserved",ManifestSHA256:plan.ID,Receipts:make([]bulk.Receipt,0,len(plan.Manifest.Members))}
 for _,d:=range plan.Manifest.Members{
  r.Receipts=append(r.Receipts,bulk.Receipt{SensorID:d.SensorID,Stream:d.Stream,BatchID:d.BatchID,SHA256:d.PayloadSHA256,RecordCount:d.RecordCount})
 }
 raw,err:=json.Marshal(containerACK{Manifest:plan.Manifest,Response:r})
 if err!=nil||len(raw)>containerACKLimit{return containerACKLimit}
 return int64(len(raw))
}
func containerCharge(c DurableContainer)int64{n:=c.StoredBytes;if n==0{n=c.Plan.WireBytes};return n+containerACKReserve(c.Plan)}
func(p *ContainerPool) addUsed(n int64)error{
 if n<0||p.used>int64(^uint64(0)>>1)-n{return ErrPoolCapacity}
 p.used+=n;return nil
}
func(p *ContainerPool) addPending(c DurableContainer)error{
 if _,ok:=p.pending[c.Plan.ID];ok{return ErrConflict}
 var encoded int64
 for _,d:=range c.Plan.Manifest.Members{encoded+=int64(d.EncodedBytes)}
 offset:=c.Plan.WireBytes-encoded
 for _,v:=range c.Plan.Manifest.Members{
  d:=Descriptor(v);key:=batchKey(d)
  if !p.managed(d){return ErrConflict}
  if _,ok:=p.members[key];ok{return ErrConflict}
  if old,ok:=p.acknowledged[key];ok&&old!=d{return ErrConflict}
  p.members[key]=containerMember{d:d,id:c.Plan.ID,offset:offset}
  offset+=int64(d.EncodedBytes)
 }
 p.pending[c.Plan.ID]=c
 return p.addUsed(containerCharge(c))
}
func(p *ContainerPool) parseACK(id string)(containerACK,bulk.Plan,int64,error){
 var a containerACK
 raw,err:=readBounded(p.ackPath(id),containerACKLimit);if err!=nil{return a,bulk.Plan{},0,err}
 if err=strictJSON(raw,&a);err!=nil{return a,bulk.Plan{},0,err}
 plan,err:=bulk.BuildPlan(a.Manifest,bulk.MaxWireBytes)
 if err!=nil||plan.ID!=id||bulk.ValidateResponse(plan,a.Response)!=nil{return a,bulk.Plan{},0,ErrReceipt}
 for _,d:=range plan.Manifest.Members{if !p.managed(Descriptor(d)){return a,bulk.Plan{},0,ErrConflict}}
 return a,plan,int64(len(raw)),nil
}
func(p *ContainerPool) rememberACK(id string,a containerACK,size int64)error{
 if _,ok:=p.acks[id];ok{return ErrConflict}
 for _,v:=range a.Manifest.Members{
  d:=Descriptor(v);key:=batchKey(d)
  if _,ok:=p.acknowledged[key];ok{return ErrConflict}
  p.acknowledged[key]=d
 }
 p.acks[id]=a;return p.addUsed(size)
}

// recover validates all namespace metadata before cleanup. An ACK may
// coexist with its container after interruption. The ACK must match that
// exact manifest; only then may recovery remove the container. Unsettled
// payloads are not opened or decompressed during startup.
func(p *ContainerPool) recover(migrating bool)error{
 entries,err:=os.ReadDir(p.root);if err!=nil{return err}
 var temporary []string
 for _,e:=range entries{
  name:=e.Name();if name==".lock"{continue}
  info,err:=e.Info();if err!=nil{return err}
  if !info.Mode().IsRegular()||info.Mode().Perm()&0077!=0{return ErrConflict}
  if strings.HasPrefix(name,".pending-"){temporary=append(temporary,name);continue}
  if migrating&&(strings.HasSuffix(name,".batch")||strings.HasSuffix(name,".ack")){if !validDigest(strings.TrimSuffix(name,filepath.Ext(name))){return ErrConflict};continue}
  if strings.HasSuffix(name,".bulk-ack"){
   id:=strings.TrimSuffix(name,".bulk-ack");if !validDigest(id){return ErrConflict}
   a,_,n,err:=p.parseACK(id);if err!=nil{return err}
   if err=p.rememberACK(id,a,n);err!=nil{return err}
  }else if !strings.HasSuffix(name,".bulk"){return errors.New("sender: legacy or unknown pool object; explicit migration required")}
 }
 var settled []string
 for _,e:=range entries{
  if !strings.HasSuffix(e.Name(),".bulk"){continue}
  c,err:=OpenDurableContainer(filepath.Join(p.root,e.Name()),p.wireLimit);if err!=nil{return err}
  if a,ok:=p.acks[c.Plan.ID];ok{
   if bulk.ValidateResponse(c.Plan,a.Response)!=nil{return ErrReceipt}
   settled=append(settled,c.Path);continue
  }
  // An ACK for a different manifest cannot overlap pending custody.
  for _,d:=range c.Plan.Manifest.Members{if _,ok:=p.acknowledged[batchKey(Descriptor(d))];ok{return ErrConflict}}
  if err=p.addPending(c);err!=nil{return err}
 }
 if len(temporary)+len(settled)>0{
  if err=p.syncDir();err!=nil{return err}
  for _,path:=range settled{if err=os.Remove(path);err!=nil{return err}}
  for _,name:=range temporary{if err=os.Remove(filepath.Join(p.root,name));err!=nil{return err}}
  if err=p.syncDir();err!=nil{return err}
 }
 return nil
}

// Existing proves a replayed release before it can be retired. Normal
// unseen releases take only an indexed lookup. On a crash-window replay
// of pending custody, prove just the matching member, never the entire
// container or unrelated backlog. An ACK is already receiver proof.
func(p *ContainerPool) Existing(r Release)(bool,error){
 p.mu.Lock();defer p.mu.Unlock()
 if err:=p.valid();err!=nil{return false,err}
 key:=batchKey(r.descriptor())
 if d,ok:=p.acknowledged[key];ok{if !r.matches(d){return false,ErrConflict};return true,nil}
 m,ok:=p.members[key];if !ok{return false,nil}
 if !r.matches(m.d){return false,ErrConflict}
 c:=p.pending[m.id]
 f,err:=c.Open();if err!=nil{return false,err}
 defer f.Close()
 // Open returns a file, but the public reader interface is deliberately
 // generic. Seek only this exact immutable member.
 reader,ok:=f.(io.ReaderAt);if !ok{return false,ErrConflict}
 if err=bulk.DecodeMemberTo(bulk.Descriptor(m.d),io.NewSectionReader(reader,m.offset,int64(m.d.EncodedBytes)),io.Discard);err!=nil{return false,err}
 return true,nil
}

func(p *ContainerPool) Publish(m bulk.Manifest,open func(bulk.Descriptor)(io.ReadCloser,error))(DurableContainer,error){
 return p.publishContainer(m,0,func(plan bulk.Plan)(DurableContainer,error){
  return PublishDurableContainer(p.root,p.wireLimit,p.budget,plan.Manifest,open)
 })
}
// PublishPrepared finalizes the already compressed private file in place.
// The handoff owns its physical reservation through this call.
func(p *ContainerPool) PublishPrepared(ctx context.Context,m bulk.Manifest,f *os.File)(DurableContainer,error){
 return p.publishContainer(m,localFooterBytes,func(plan bulk.Plan)(DurableContainer,error){
  return publishPreparedContainer(ctx,p.root,p.wireLimit,plan,f)
 })
}
func(p *ContainerPool) publishContainer(m bulk.Manifest,overhead int64,write func(bulk.Plan)(DurableContainer,error))(DurableContainer,error){
 p.publishMu.Lock();defer p.publishMu.Unlock()
 plan,err:=bulk.BuildPlan(m,p.wireLimit);if err!=nil{return DurableContainer{},err}
 charge:=plan.WireBytes+overhead+containerACKReserve(plan)
 p.mu.Lock()
 if err=p.valid();err!=nil{p.mu.Unlock();return DurableContainer{},err}
 for _,v:=range plan.Manifest.Members{
  d:=Descriptor(v);key:=batchKey(d)
  if !p.managed(d){p.mu.Unlock();return DurableContainer{},ErrConflict}
  if _,ok:=p.members[key];ok{p.mu.Unlock();return DurableContainer{},ErrConflict}
  if _,ok:=p.acknowledged[key];ok{p.mu.Unlock();return DurableContainer{},ErrConflict}
 }
 if charge>p.limit-p.used-p.reserved{p.mu.Unlock();return DurableContainer{},ErrPoolCapacity}
 p.reserved+=charge;p.mu.Unlock()
 c,err:=write(plan)
 p.mu.Lock();defer p.mu.Unlock()
 p.reserved-=charge
 if err!=nil{
  // A failure after link publication may leave a valid container on
  // disk. Never continue with a stale index; reopen/reconcile first.
  if _,e:=os.Lstat(filepath.Join(p.root,plan.ID+".bulk"));!errors.Is(e,os.ErrNotExist){p.fault=errors.Join(err,e)}
  return DurableContainer{},err
 }
 if err=p.addPending(c);err!=nil{p.fault=err;return DurableContainer{},err}
 if uint64(c.Plan.WireBytes)>^uint64(0)-p.stagedWireBytes{p.stagedWireBytes=^uint64(0)}else{p.stagedWireBytes+=uint64(c.Plan.WireBytes)}
 return c,nil
}

func(p *ContainerPool) PendingContainers()([]DurableContainer,error){
 p.mu.Lock();defer p.mu.Unlock()
 if err:=p.valid();err!=nil{return nil,err}
 out:=make([]DurableContainer,0,len(p.pending))
 for _,c:=range p.pending{out=append(out,c)}
 // Oldest first, with a stable tie-breaker. Never let a new release
 // indefinitely displace a retained outage container.
 sort.Slice(out,func(i,j int)bool{
  if out[i].StagedAt.Equal(out[j].StagedAt){return out[i].Plan.ID<out[j].Plan.ID}
  return out[i].StagedAt.Before(out[j].StagedAt)
 })
 return out,nil
}

// Settle requires the exact authenticated aggregate response. One synced
// ACK is published before one container unlink; restart reconciles the
// interruption between those barriers. No per-member ACK files.
func(p *ContainerPool) Settle(c DurableContainer,r bulk.Response)(err error){
 p.mu.Lock();defer p.mu.Unlock()
 if err=p.valid();err!=nil{return err}
 old,ok:=p.pending[c.Plan.ID];if !ok{return ErrConflict}
 if old.Path!=c.Path||old.Plan.WireBytes!=c.Plan.WireBytes||bulk.ValidateResponse(old.Plan,r)!=nil{return ErrReceipt}
 a:=containerACK{Manifest:old.Plan.Manifest,Response:r}
 raw,err:=json.Marshal(a);if err!=nil{return err}
 if len(raw)>containerACKLimit||int64(len(raw))>containerACKReserve(old.Plan){return ErrReceipt}
 // Preserve a single aggregate proof; physical settlement reserve is
 // admitted separately from the existing logical reservation.
 err=p.budget.write(p.root,uint64(len(raw)),true,func()error{return (&Pool{root:p.root}).publish(p.ackPath(old.Plan.ID),raw)})
 if err!=nil{p.fault=err;return err}
 if err=os.Remove(old.Path);err==nil{err=p.syncDir()}
 if err!=nil{p.fault=err;return err}
 p.used-=containerCharge(old)
 delete(p.pending,old.Plan.ID)
 for _,d:=range old.Plan.Manifest.Members{delete(p.members,batchKey(Descriptor(d)))}
 if err=p.rememberACK(old.Plan.ID,a,int64(len(raw)));err!=nil{p.fault=err;return err}
 return nil
}

// ContainerPayloadHash is used for diagnostic proof without changing
// custody. The transport relies on independent receiver validation.
func ContainerPayloadHash(r io.Reader)(string,error){
 h:=sha256.New();if _,err:=io.Copy(h,r);err!=nil{return "",err}
 return hex.EncodeToString(h.Sum(nil)),nil
}
