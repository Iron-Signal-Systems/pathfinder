//go:build linux || freebsd || darwin

package sender

import(
 "context"
 "errors"
 "fmt"
 "os"
 "sync"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/managedprofile"
)

type ContainerStatus struct {
 Pending int `json:"pending"`
 WireBytes int64 `json:"wire_bytes"`
 LogicalBytes int64 `json:"logical_bytes"`
 ReservedBytes int64 `json:"reserved_bytes"`
 LimitBytes int64 `json:"limit_bytes"`
 ACKs int `json:"acks"`
 Settled uint64 `json:"settled"`
 Compacted uint64 `json:"compacted"`
 TransferFailures uint64 `json:"transfer_failures"`
}

type containerCounters struct{
 serviceCounters
 muContainers sync.Mutex
 settled,compacted,failures uint64
}
func(c *containerCounters) transferred(success bool){
 c.muContainers.Lock();defer c.muContainers.Unlock()
 if success{c.settled++}else{c.failures++}
}
func(c *containerCounters) reclaimed(n int){
 c.muContainers.Lock();defer c.muContainers.Unlock();c.compacted+=uint64(n)
}

func(p *ContainerPool) containerSnapshot(c *containerCounters,lanes []*ReleaseSpool,started time.Time,final bool)ServiceStatus{
 st:=ServiceStatus{StartedAt:started,ObservedAt:time.Now().UTC(),Final:final,SnapshotComplete:true,Lanes:make([]LaneStatus,0,len(lanes)),Containers:&ContainerStatus{}}
 fail:=func(){st.SnapshotComplete=false;st.SnapshotError="storage_snapshot_unavailable"}
 c.mu.Lock()
 for _,s:=range lanes{st.Lanes=append(st.Lanes,*c.lanes[s.stream])}
 c.mu.Unlock()
 c.muContainers.Lock()
 st.Containers.Settled=c.settled;st.Containers.Compacted=c.compacted;st.Containers.TransferFailures=c.failures
 c.muContainers.Unlock()
 idx:=map[string]int{}
 for i,s:=range lanes{idx[s.stream]=i}
 p.mu.Lock()
 if p.valid()!=nil{fail()}
 st.Containers.Pending=len(p.pending);st.Containers.ACKs=len(p.acks)
 st.Containers.LogicalBytes=p.used;st.Containers.ReservedBytes=p.reserved;st.Containers.LimitBytes=p.limit
 for _,v:=range p.pending{
  st.Containers.WireBytes+=v.Plan.WireBytes
  for _,d:=range v.Plan.Manifest.Members{
   i,ok:=idx[d.Stream];if !ok{fail();continue}
   l:=&st.Lanes[i]
   l.PendingBatches++;l.PendingRecords+=uint64(d.RecordCount);l.PendingEncodedBytes+=uint64(d.EncodedBytes)
   if l.OldestPendingAt==nil||v.StagedAt.Before(*l.OldestPendingAt){t:=v.StagedAt;l.OldestPendingAt=&t}
  }
 }
 p.mu.Unlock()
 for i,s:=range lanes{
  l:=&st.Lanes[i]
  // Health reporting must not block a producer or a retiring rollover.
  lock,err:=s.lock(".release-lock",true)
  if err!=nil{fail();continue}
  keys,used,e:=s.keysAndUsed()
  if e==nil&&len(keys)>0{
   info,x:=os.Lstat(s.path(keys[0]));if x!=nil||!info.Mode().IsRegular(){fail()}else{t:=info.ModTime().UTC();l.OldestReleaseAt=&t}
  }
  lock.Close()
  if e!=nil{fail();continue}
  l.ReleaseBatches=len(keys);l.ReleaseBytes=used
 }
 return st
}

// RunContainerService owns one sequential delivery loop, configured independent
// rollover loops, and bounded aggregate ACK compaction. No lane waits for
// another lane to finish collection or compression. Publication alone is
// serialized inside the shared capacity authority.
func(p *ContainerPool) RunContainerService(ctx context.Context,c ServiceConfig,t BulkContainerTransport,lanes ...*ReleaseSpool)error{
 if ctx==nil||t==nil||c.Emit==nil||c.HealthInterval<=0||len(lanes)<2||len(lanes)>7||
 c.Delivery.BulkBytes!=p.wireLimit||c.Delivery.Workers!=1||c.Delivery.PollInterval<=0||c.Delivery.RetryBackoff<=0||c.Delivery.TransferTimeout<=0||
 c.Rollover.Interval<=0||c.Rollover.MaxReleasesPerIteration<1||c.Rollover.MaxReceiptsPerIteration<1||
 c.Delivery.Report!=nil||c.Rollover.Report!=nil{return errors.New("sender: invalid container service configuration")}
 if err:=c.Backlog.validate();err!=nil{return err}
 counters:=&containerCounters{serviceCounters:serviceCounters{lanes:map[string]*LaneStatus{}}}
 roots:=map[string]bool{}
 for _,s:=range lanes{
  if s==nil||s.sensor!=p.sensor||counters.lanes[s.stream]!=nil||roots[s.root]||overlaps(p.root,s.root)||!sameBudget(s.budget,p.budget){return ErrConflict}
  for r:=range roots{if overlaps(r,s.root){return ErrConflict}}
  expected:="1";if s.stream=="observations"{expected=p.observationVersion}else if s.stream=="health"{expected="2"}
  if s.version!=expected{return ErrConflict}
  roots[s.root]=true
  counters.lanes[s.stream]=&LaneStatus{Stream:s.stream}
 }
 if p.wirelessAdmission{if err:=managedprofile.ValidateCandidate(counters.lanes);err!=nil{return err}}else if err:=managedprofile.Validate(counters.lanes);err!=nil{return err}
 p.mu.Lock()
 if err:=p.valid();err!=nil{p.mu.Unlock();return err}
 if p.running{p.mu.Unlock();return ErrConflict}
 for _,v:=range p.pending{for _,d:=range v.Plan.Manifest.Members{if counters.lanes[d.Stream]==nil{p.mu.Unlock();return ErrConflict}}}
 for _,v:=range p.acks{for _,d:=range v.Manifest.Members{if counters.lanes[d.Stream]==nil{p.mu.Unlock();return ErrConflict}}}
 p.running=true;p.mu.Unlock()
 defer func(){p.mu.Lock();p.running=false;p.mu.Unlock()}()
 child,cancel:=context.WithCancel(ctx);defer cancel()
 started:=time.Now().UTC()
 report:=func(final bool)error{
  st:=p.containerSnapshot(counters,lanes,started,final)
  if c.Backlog.Target>0{
   p.mu.Lock();staged:=p.stagedWireBytes;p.mu.Unlock()
   var free *uint64
   if p.budget!=nil{n,e:=p.budget.free();if e!=nil{st.SnapshotComplete=false;st.SnapshotError="filesystem_capacity_unavailable"}else{free=&n}}
   st.Backlog=buildBacklogStatus(st,c.Backlog,staged,free,p.budget)
  }
  return c.Emit(st)
 }
 if err:=report(false);err!=nil{return err}
 done:=make(chan error,len(lanes)+2)
 go func(){done<-p.deliverContainers(child,c.Delivery,t,counters)}()
 for _,lane:=range lanes{
  s:=lane
  go func(){done<-p.rollContainerLane(child,c.Rollover,s,counters)}()
 }
 go func(){
  for child.Err()==nil{
   n,e:=p.CompactContainerReceipts(child,c.Rollover.MaxReceiptsPerIteration,lanes...)
   counters.reclaimed(n)
   if e!=nil{done<-e;return}
   if !waitBulk(child,c.Rollover.Interval){break}
  }
  done<-nil
 }()
 ticker:=time.NewTicker(c.HealthInterval);defer ticker.Stop()
 var result error
 exited:=0
 running:=true
 for running{
  select{
  case <-ctx.Done():running=false
  case e:=<-done:
   exited++
   if e==nil&&ctx.Err()==nil{e=errors.New("sender: container loop exited unexpectedly")}
   result=errors.Join(result,e);running=false
  case <-ticker.C:
   if e:=report(false);e!=nil{result=e;running=false}
  }
 }
 cancel()
 for exited<len(lanes)+2{result=errors.Join(result,<-done);exited++}
 return errors.Join(result,report(true))
}

func(p *ContainerPool) deliverContainers(ctx context.Context,c DeliveryConfig,t BulkContainerTransport,counters *containerCounters)error{
 for ctx.Err()==nil{
  pending,err:=p.PendingContainers();if err!=nil{return err}
  if len(pending)==0{if !waitBulk(ctx,c.PollInterval){return nil};continue}
  v:=pending[0]
  // Retain the same immutable container through endpoint backoff.
  for ctx.Err()==nil{
   transfer,cancel:=context.WithTimeout(ctx,c.TransferTimeout)
   response,e:=t.DeliverBulkBody(transfer,v.Plan,v.Open);cancel()
   if e==nil&&bulk.ValidateResponse(v.Plan,response)!=nil{e=ErrReceipt}
   if e!=nil{
    if ctx.Err()!=nil{return nil}
    counters.transferred(false)
    counters.delivery(DeliveryEvent{Descriptor:Descriptor(v.Plan.Manifest.Members[0]),Err:e})
    if errors.Is(e,ErrConflict)||errors.Is(e,ErrReceipt){return e}
    if !waitBulk(ctx,c.RetryBackoff){return nil}
    continue
   }
   // Once the authenticated response exists, finish the small local
   // receipt transaction even if shutdown has been requested.
   if e=p.Settle(v,response);e!=nil{return e}
   counters.transferred(true)
   for i,d:=range v.Plan.Manifest.Members{
    counters.delivery(DeliveryEvent{Descriptor:Descriptor(d),Receipt:Receipt(response.Receipts[i])})
   }
   break
  }
 }
 return nil
}

func(p *ContainerPool) rollContainerLane(ctx context.Context,c RolloverConfig,s *ReleaseSpool,counters *containerCounters)error{
 // Process a bounded released snapshot immediately, then at the
 // configured cadence. If a snapshot exceeds one wire container,
 // continue within the iteration rather than sleeping between chunks.
 ticker:=time.NewTicker(c.Interval);defer ticker.Stop()
 for ctx.Err()==nil{
  moved:=0
  lock,e:=s.lock(".release-lock",true)
  var keys []string
  if e==nil{
   keys,_,e=s.keysAndUsed();lock.Close()
   if len(keys)>c.MaxReleasesPerIteration{keys=keys[:c.MaxReleasesPerIteration]}
  }else if isContainerLockBusy(e){e=nil}
  for e==nil&&len(keys)>0&&ctx.Err()==nil{
   n,err:=s.handoffContainerSnapshot(ctx,p.root,p.wireLimit,len(keys),p,keys)
   moved+=n;e=err
   if n<0||n>len(keys){return ErrConflict}
   keys=keys[n:]
   if n==0{break}
  }
  if ctx.Err()!=nil{return nil}
  if isContainerLockBusy(e){e=nil}
  counters.rollover(RolloverEvent{Stream:s.stream,Moved:moved,Err:e})
  if e!=nil{
   // Capacity/temporary storage errors leave the original releases
   // intact. Identity or uncertain pool mutation requires recovery.
   p.mu.Lock();fault:=p.valid();p.mu.Unlock()
   if fault!=nil{return fault}
   if errors.Is(e,ErrConflict)||errors.Is(e,ErrReceipt){return fmt.Errorf("sender: container rollover %s: %w",s.stream,e)}
  }
  select{case <-ctx.Done():return nil;case <-ticker.C:}
 }
 return nil
}
