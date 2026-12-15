// Package budget provides conservative, process-local acquisition admission.
// ZFS quotas and host resource controls remain the authoritative hard limits.
package budget

import (
 "errors"
 "sync"
 "time"
)

const maxBytes int64 = 1<<60

type Limits struct {
 ParentBytes, StagingBytes, ArtifactBytes int64
 PoolReserveBytes int64
 // CriticalPercent is the admission ceiling for the OPTIC parent quota.
 CriticalPercent int
 MaxSampleAge time.Duration
}

// Sample comes from authoritative storage discovery, including snapshots and
// descendants. PoolFree is allocatable pool capacity before our reservations.
// ParentUsed includes StagingUsed and ArtifactUsed, not additional to them.
type Sample struct {
 At time.Time
 ParentUsed, StagingUsed, ArtifactUsed, PoolFree int64
}

// Request reserves raw staging and compressed publication space plus a
// configured conservative allowance for metadata/allocation overhead.
// Availability captures actual allocatable bytes per dataset, including
// inherited quotas, reservations and pool constraints. It is separate from
// used/quota accounting; neither measurement may substitute for the other.
type Availability struct { Parent, Staging, Artifacts int64 }

type Request struct { RawBytes, CompressedBytes, OverheadBytes int64 }
type Lease struct { id uint64; owner *Budget }
type Budget struct {
 mu sync.Mutex
 limits Limits
 sample Sample
 available *Availability
 active map[uint64]Request
 serial uint64
 // Held reservations and settled conservative debits share these totals.
 // A successful refresh while quiescent replaces all accounting.
 raw, compressed, overhead int64
 paused bool
}

func New(l Limits) (*Budget,error) {
 if l.ParentBytes<1 || l.ParentBytes>maxBytes || l.StagingBytes<1 || l.ArtifactBytes<1 || l.StagingBytes>l.ParentBytes || l.ArtifactBytes>l.ParentBytes-l.StagingBytes || l.PoolReserveBytes<0 || l.PoolReserveBytes>maxBytes || l.CriticalPercent<1 || l.CriticalPercent>=100 || l.MaxSampleAge<=0 {return nil,errors.New("invalid storage limits")}
 return &Budget{limits:l,active:make(map[uint64]Request)},nil
}

// Refresh is allowed only after all leases have settled and dispatch is idle.
// The caller must take the storage sample while acquisition is quiescent and
// reconcile orphan/staging files before claiming their space is available.
func(b *Budget)Refresh(s Sample)error{
 return b.refresh(s,nil)
}
// RefreshMeasured is required for live admission. Refresh remains available
// for deterministic legacy fixtures. Both require quiescent acquisition.
func(b *Budget)RefreshMeasured(s Sample,a Availability)error{
 for _,n:=range []int64{a.Parent,a.Staging,a.Artifacts}{if n<0||n>maxBytes{return errors.New("invalid dataset availability")}}
 return b.refresh(s,&a)
}
func(b *Budget)refresh(s Sample,a *Availability)error{
 b.mu.Lock();defer b.mu.Unlock()
 if len(b.active)!=0{return errors.New("cannot refresh with active storage leases")}
 if s.At.IsZero() || (!b.sample.At.IsZero()&&!s.At.After(b.sample.At)) || s.ParentUsed<0 || s.ParentUsed>maxBytes || s.StagingUsed<0 || s.ArtifactUsed<0 || s.StagingUsed>s.ParentUsed || s.ArtifactUsed>s.ParentUsed-s.StagingUsed || s.PoolFree<0 || s.PoolFree>maxBytes{return errors.New("invalid or stale storage sample")}
 b.sample=s;b.available=a;b.raw=0;b.compressed=0;b.overhead=0;return nil
}

// Pause prevents new reservations without revoking already admitted work.
func(b *Budget)Pause(v bool){b.mu.Lock();defer b.mu.Unlock();b.paused=v}

func(b *Budget)Reserve(now time.Time,r Request)(Lease,error){
 b.mu.Lock();defer b.mu.Unlock()
 l,s:=b.limits,b.sample
 if b.paused||s.At.IsZero()||now.Before(s.At)||now.Sub(s.At)>l.MaxSampleAge{return Lease{},errors.New("storage admission paused or sample stale")}
 if r.RawBytes<1||r.CompressedBytes<1||r.OverheadBytes<1||r.RawBytes>maxBytes||r.CompressedBytes>maxBytes||r.OverheadBytes>maxBytes{return Lease{},errors.New("invalid storage reservation")}
 // Ceiling calculation avoids overflowing quota*percentage. Conservative
 // rounding leaves at most one extra byte unavailable.
 ceiling:=(l.ParentBytes/100)*int64(l.CriticalPercent)+(l.ParentBytes%100)*int64(l.CriticalPercent)/100
 if !fits(l.StagingBytes,s.StagingUsed,b.raw,r.RawBytes)||!fits(l.ArtifactBytes,s.ArtifactUsed,b.compressed,r.CompressedBytes)||!fits(ceiling,s.ParentUsed,b.raw,b.compressed,b.overhead,r.RawBytes,r.CompressedBytes,r.OverheadBytes)||!fits(s.PoolFree,l.PoolReserveBytes,b.raw,b.compressed,b.overhead,r.RawBytes,r.CompressedBytes,r.OverheadBytes){return Lease{},errors.New("insufficient reserved storage capacity")}
 if a:=b.available;a!=nil&&(!fits(a.Staging,b.raw,r.RawBytes)||!fits(a.Artifacts,b.compressed,r.CompressedBytes)||!fits(a.Parent,b.raw,b.compressed,b.overhead,r.RawBytes,r.CompressedBytes,r.OverheadBytes)){return Lease{},errors.New("insufficient measured dataset availability")}
 if b.serial==^uint64(0){return Lease{},errors.New("storage lease identity exhausted")}
 b.serial++;b.active[b.serial]=r;b.raw+=r.RawBytes;b.compressed+=r.CompressedBytes;b.overhead+=r.OverheadBytes
 return Lease{b.serial,b},nil
}

func fits(limit int64, amounts ...int64)bool{for _,n:=range amounts{if n<0||n>limit{return false};limit-=n};return true}

// Settle never assumes deletion reclaimed ZFS allocation: all reserved bytes
// remain charged until a fresh, quiescent sample. This also covers uncertain
// outcomes, snapshots, failed cleanup and orphaned published artifacts.
// Call only when the acquisition and all its subprocesses have stopped.
func(b *Budget)Settle(l Lease)error{
 b.mu.Lock();defer b.mu.Unlock()
 if l.owner!=b||l.id==0{return errors.New("foreign storage lease")}
 if _,ok:=b.active[l.id];!ok{return errors.New("stale storage lease")}
 delete(b.active,l.id);return nil
}
