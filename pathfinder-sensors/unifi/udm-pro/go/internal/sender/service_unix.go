//go:build linux || freebsd || darwin

package sender

import (
 "context"
 "errors"
 "fmt"
 "os"
 "strings"
 "sync"
 "time"
)

type LaneStatus struct{
 Stream string `json:"stream"`
 ReleaseBatches int `json:"release_batches"`
 ReleaseBytes int64 `json:"release_bytes"`
 PendingBatches int `json:"pending_batches"`
 PendingRecords uint64 `json:"pending_records"`
 PendingEncodedBytes uint64 `json:"pending_encoded_bytes"`
 OldestPendingAt *time.Time `json:"oldest_pending_at,omitempty"`
 OldestReleaseAt *time.Time `json:"oldest_release_at,omitempty"`
 HandoffBatches uint64 `json:"handoff_batches"`
 HandoffFailures uint64 `json:"handoff_failures"`
 ReceiptsReclaimed uint64 `json:"receipts_reclaimed"`
 DeliverySettled uint64 `json:"delivery_settled"`
 DeliveryRecords uint64 `json:"delivery_records"`
 DuplicateReceipts uint64 `json:"duplicate_receipts"`
 DeliveryFailures uint64 `json:"delivery_failures"`
 LastDeliveryError string `json:"last_delivery_error,omitempty"`
 LastHandoffError string `json:"last_handoff_error,omitempty"`
}
type ServiceStatus struct{
 StartedAt time.Time `json:"started_at"`
 ObservedAt time.Time `json:"observed_at"`
 Final bool `json:"final"`
 SnapshotComplete bool `json:"snapshot_complete"`
 SnapshotError string `json:"snapshot_error,omitempty"`
 Lanes []LaneStatus `json:"lanes"`
 Containers *ContainerStatus `json:"containers,omitempty"`
 Backlog *BacklogStatus `json:"backlog,omitempty"`
}
type ServiceConfig struct{
 Delivery DeliveryConfig
 Rollover RolloverConfig
 HealthInterval time.Duration
 Backlog BacklogPolicy
 // Emit is called only on the service coordinator. Output should be
 // consumed promptly; no per-batch log file is created by the service.
 Emit func(ServiceStatus)error
}
type serviceCounters struct{
 mu sync.Mutex
 lanes map[string]*LaneStatus
}
func errorClass(err error)string{
 var rejected *bulkReceiverError
 if errors.As(err,&rejected){return rejected.class()}
 switch{
 case err==nil:return ""
 case errors.Is(err,ErrPoolCapacity):return "pool_capacity"
 case errors.Is(err,ErrSpoolCapacity):return "release_capacity"
 case errors.Is(err,ErrVolumeCapacity):return "volume_capacity"
 case errors.Is(err,ErrConflict):return "identity_conflict"
 case errors.Is(err,ErrReceipt):return "receipt_mismatch"
 case errors.Is(err,ErrRevocation):return "revocation_unavailable_or_rejected"
 case errors.Is(err,context.DeadlineExceeded):return "deadline"
 default:return "operation_failed"
 }
}
func(c *serviceCounters) delivery(e DeliveryEvent){
 c.mu.Lock();defer c.mu.Unlock()
 l:=c.lanes[e.Descriptor.Stream];if l==nil{return}
 if e.Err!=nil{l.DeliveryFailures++;l.LastDeliveryError=errorClass(e.Err);return}
 l.DeliverySettled++;l.DeliveryRecords+=uint64(e.Descriptor.RecordCount)
 if e.Receipt.AlreadyPreserved{l.DuplicateReceipts++}
 // Retain the last failure class even after successful retry.
}
func(c *serviceCounters) rollover(e RolloverEvent){
 c.mu.Lock();defer c.mu.Unlock()
 l:=c.lanes[e.Stream];if l==nil{return}
 l.HandoffBatches+=uint64(e.Moved);l.ReceiptsReclaimed+=uint64(e.ReceiptsReclaimed)
 if e.Err!=nil{l.HandoffFailures++}
 l.LastHandoffError=errorClass(e.Err)
}
func(p *Pool) serviceSnapshot(c *serviceCounters,lanes []*ReleaseSpool,started time.Time,final bool)ServiceStatus{
 st:=ServiceStatus{StartedAt:started,ObservedAt:time.Now().UTC(),Final:final,SnapshotComplete:true,Lanes:make([]LaneStatus,0,len(lanes))}
 c.mu.Lock()
 for _,s:=range lanes{st.Lanes=append(st.Lanes,*c.lanes[s.stream])}
 c.mu.Unlock()
 // These are independently sampled queue sizes, not an atomic
 // cross-producer custody reconciliation.
 fail:=func(){st.SnapshotComplete=false;st.SnapshotError="storage_snapshot_unavailable"}
 headers,err:=p.pendingHeaders()
 if err!=nil{fail()}
 for i,s:=range lanes{
  l:=&st.Lanes[i]
  lock,err:=s.lock(".release-lock",false)
  if err==nil{
   keys,used,e:=s.keysAndUsed();lock.Close()
   if e==nil{l.ReleaseBatches=len(keys);l.ReleaseBytes=used}else{fail()}
  }else{fail()}
  for _,h:=range headers{
   if h.d.Stream!=s.stream{continue}
   l.PendingBatches++;l.PendingRecords+=uint64(h.d.RecordCount);l.PendingEncodedBytes+=uint64(h.d.EncodedBytes)
   if l.OldestPendingAt==nil||h.staged.Before(*l.OldestPendingAt){t:=h.staged.UTC();l.OldestPendingAt=&t}
  }
 }
 return st
}

// RunService owns the two independent sender loops. A terminal loop or
// diagnostic output failure cancels both; ordinary delivery/lane errors
// stay in their own retry paths. Shutdown joins admitted work before final
// status. The caller owns the pool and closes it only after this returns.
func(p *Pool) RunService(ctx context.Context,c ServiceConfig,transport DeliveryTransport,lanes ...*ReleaseSpool)error{
 if ctx==nil||transport==nil||c.Emit==nil||c.HealthInterval<=0||len(lanes)!=4{
  return errors.New("sender: invalid service configuration")
 }
 if c.Delivery.Report!=nil||c.Rollover.Report!=nil{return errors.New("sender: service owns reporting callbacks")}
 counters:=&serviceCounters{lanes:map[string]*LaneStatus{}}
 sensor:=""
 for _,s:=range lanes{
  if s==nil||counters.lanes[s.stream]!=nil||sensor!=""&&sensor!=s.sensor{return errors.New("sender: invalid service lanes")}
  sensor=s.sensor;counters.lanes[s.stream]=&LaneStatus{Stream:s.stream}
 }
 // Prevent accidental delivery of stale data from another sensor using
 // the configured certificate, even if its receiver would reject it.
 headers,err:=p.pendingHeaders();if err!=nil{return err}
 for _,h:=range headers{if h.d.SensorID!=sensor{return ErrConflict}}
 c.Delivery.Report=counters.delivery;c.Rollover.Report=counters.rollover
 child,cancel:=context.WithCancel(ctx);defer cancel()
 started:=time.Now().UTC()
 if err=c.Emit(p.serviceSnapshot(counters,lanes,started,false));err!=nil{return err}
 done:=make(chan error,2)
 go func(){done<-p.RunDelivery(child,c.Delivery,transport)}()
 go func(){done<-p.RunRollover(child,c.Rollover,lanes...)}()
 ticker:=time.NewTicker(c.HealthInterval);defer ticker.Stop()
 var runErr error
 exited:=0
 running:=true
 for running{
  select{
  case <-ctx.Done():running=false
  case e:=<-done:exited++;runErr=errors.Join(runErr,e);if e==nil&&ctx.Err()==nil{runErr=errors.Join(runErr,errors.New("sender: loop exited unexpectedly"))};running=false
  case <-ticker.C:if e:=c.Emit(p.serviceSnapshot(counters,lanes,started,false));e!=nil{runErr=e;running=false}
  }
 }
 cancel()
 for exited<2{runErr=errors.Join(runErr,<-done);exited++}
 return errors.Join(runErr,c.Emit(p.serviceSnapshot(counters,lanes,started,true)))
}

// VerifyPoolSensor performs an offline namespace check including receipts.
// It does not send data or mutate ownership.
func(p *Pool) VerifyPoolSensor(sensor string)error{return p.verifyPoolSensor(sensor,false)}

// Managed deployments must not silently adopt historical V5 batches or receipts.
func(p *Pool) VerifyManagedPoolSensor(sensor string)error{return p.verifyPoolSensor(sensor,true)}
func(p *Pool) verifyPoolSensor(sensor string,managed bool)error{
 p.mu.Lock();defer p.mu.Unlock()
 if p.lock==nil||!identity.MatchString(sensor){return errors.New("sender: invalid pool identity check")}
 entries,err:=os.ReadDir(p.root);if err!=nil{return err}
 for _,e:=range entries{
  name:=e.Name()
  switch{
  case strings.HasSuffix(name,".batch"):
   h,err:=p.readHeader(strings.TrimSuffix(name,".batch"));if err!=nil{return err}
   if h.d.SensorID!=sensor||managed&&h.d.Stream=="observations"&&h.d.SchemaVersion!=ManagedObservationVersion{return fmt.Errorf("%w: pool sensor or schema differs",ErrConflict)}
  case strings.HasSuffix(name,".ack"):
   a,err:=p.receipt(strings.TrimSuffix(name,".ack"));if err!=nil{return err}
   if a.Descriptor.SensorID!=sensor||managed&&a.Descriptor.Stream=="observations"&&a.Descriptor.SchemaVersion!=ManagedObservationVersion{return fmt.Errorf("%w: receipt sensor differs",ErrConflict)}
  }
 }
 return nil
}
