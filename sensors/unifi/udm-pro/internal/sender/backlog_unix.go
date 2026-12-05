//go:build linux || freebsd || darwin

package sender

import("errors";"time";"math")

// BacklogPolicy sets a reporting target, never a deletion/expiry policy.
// Zero-valued policy retains historical status output.
type BacklogPolicy struct{
 Target time.Duration
 WarningPercent,CriticalPercent int
}
func(p BacklogPolicy)Validate()error{return p.validate()}
func(p BacklogPolicy)validate()error{
 if p.Target==0&&p.WarningPercent==0&&p.CriticalPercent==0{return nil}
 if p.Target<time.Second||p.Target>365*24*time.Hour||p.WarningPercent<1||p.CriticalPercent<=p.WarningPercent||p.CriticalPercent>100{return errors.New("sender: invalid backlog reporting policy")}
 return nil
}
type BacklogStatus struct{
 TargetSeconds int64 `json:"target_seconds"`
 WarningPercent int `json:"warning_percent"`
 CriticalPercent int `json:"critical_percent"`
 State string `json:"state"`
 PoolUsedBytes int64 `json:"pool_used_bytes"`
 PoolLimitBytes int64 `json:"pool_limit_bytes"`
 PoolAvailableBytes int64 `json:"pool_available_bytes"`
 PoolUsedPercent float64 `json:"pool_used_percent"`
 RawReleaseBytes int64 `json:"raw_release_bytes"`
 OldestCustodyAt *time.Time `json:"oldest_custody_at,omitempty"`
 OldestCustodySeconds int64 `json:"oldest_custody_seconds"`
 FilesystemFreeBytes *uint64 `json:"filesystem_free_bytes,omitempty"`
 FilesystemMinimumFreeBytes uint64 `json:"filesystem_minimum_free_bytes,omitempty"`
 NewlyStagedWireBytes uint64 `json:"newly_staged_wire_bytes"`
 ObservedStagingBytesPerHour *float64 `json:"observed_staging_bytes_per_hour,omitempty"`
 EstimatedAdditionalPoolHours *float64 `json:"estimated_additional_pool_hours,omitempty"`
 TargetCapacityEstimateBytes *float64 `json:"target_capacity_estimate_bytes,omitempty"`
 EstimateBasis string `json:"estimate_basis,omitempty"`
}
func buildBacklogStatus(st ServiceStatus,p BacklogPolicy,staged uint64,free *uint64,budget *VolumeBudget)*BacklogStatus{
 b:=&BacklogStatus{TargetSeconds:int64(p.Target/time.Second),WarningPercent:p.WarningPercent,CriticalPercent:p.CriticalPercent,State:"normal",FilesystemFreeBytes:free,NewlyStagedWireBytes:staged}
 if budget!=nil{b.FilesystemMinimumFreeBytes=budget.minFree}
 if st.Containers==nil||!st.SnapshotComplete{b.State="unknown"}
 if c:=st.Containers;c!=nil&&c.LimitBytes>0{
  b.PoolLimitBytes=c.LimitBytes
  b.PoolUsedBytes=c.LogicalBytes+c.ReservedBytes
  b.PoolAvailableBytes=max(0,c.LimitBytes-b.PoolUsedBytes)
  b.PoolUsedPercent=100*float64(b.PoolUsedBytes)/float64(c.LimitBytes)
 }
 pressure:=false
 for _,l:=range st.Lanes{
  if l.ReleaseBytes>math.MaxInt64-b.RawReleaseBytes{b.State="unknown"}else{b.RawReleaseBytes+=l.ReleaseBytes}
  for _,at:=range []*time.Time{l.OldestPendingAt,l.OldestReleaseAt}{
   if at!=nil&&(b.OldestCustodyAt==nil||at.Before(*b.OldestCustodyAt)){t:=*at;b.OldestCustodyAt=&t}
  }
  switch l.LastHandoffError{case "pool_capacity","release_capacity","volume_capacity":pressure=true}
 }
 if b.OldestCustodyAt!=nil{b.OldestCustodySeconds=max(0,int64(st.ObservedAt.Sub(*b.OldestCustodyAt)/time.Second))}
 // Warnings cover both time and logical capacity. No behavior here
 // mutates the spool, drops data or constrains delivery.
 agePercent:=100*float64(b.OldestCustodySeconds)/float64(b.TargetSeconds)
 if b.PoolUsedPercent>=float64(p.CriticalPercent)||agePercent>=float64(p.CriticalPercent)||pressure||free!=nil&&budget!=nil&&*free<=budget.minFree{b.State="critical"}else if b.State!="unknown"&&(b.PoolUsedPercent>=float64(p.WarningPercent)||agePercent>=float64(p.WarningPercent)){b.State="warning"}
 elapsed:=st.ObservedAt.Sub(st.StartedAt)
 // No inference from a zero rate, incomplete sample, or pressure.
 // This is an observed publication rate since service start (which
 // may include draining older releases); not a measured capture rate.
 if st.SnapshotComplete&&elapsed>=time.Minute&&staged>0&&!pressure{
  rate:=float64(staged)/elapsed.Hours()
  hours:=float64(b.PoolAvailableBytes)/rate
  need:=rate*p.Target.Hours()
  b.ObservedStagingBytesPerHour=&rate;b.EstimatedAdditionalPoolHours=&hours;b.TargetCapacityEstimateBytes=&need
  b.EstimateBasis="wire_bytes_staged_since_service_start_excludes_active_raw_and_receipt_overhead"
 }
 return b
}
