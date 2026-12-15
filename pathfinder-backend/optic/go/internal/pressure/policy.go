// Package pressure supplies a deterministic acquisition admission policy.
// It does not enforce host limits or sample resources itself.
package pressure

import (
 "errors"
 "time"
)

type Threshold struct { High, Critical int }
type Config struct {
 MaxWorkers, RecoverySamples int
 MaxAge time.Duration
 CPU, Memory, Storage Threshold
}
type Sample struct {
 At time.Time
 CPUPercent, MemoryPercent, StoragePercent int
 Pending bool
}
type Decision struct { Workers int; Reason string }
// Controller is owned by one runtime coordinator; it is not concurrent-safe.
// Pressure measurements must represent configured resource budgets and host
// pressure, conservatively combined by the sampler. Unknown is not zero.
type Controller struct { cfg Config; last time.Time; workers, healthy int }
func New(c Config)(*Controller,error){
 if c.MaxWorkers<1||c.MaxWorkers>16||c.RecoverySamples<1||c.RecoverySamples>100||c.MaxAge<=0{return nil,errors.New("invalid controller configuration")}
 for _,t:=range []Threshold{c.CPU,c.Memory,c.Storage}{if t.High<1||t.High>=t.Critical||t.Critical>100{return nil,errors.New("invalid pressure threshold")}}
 return &Controller{cfg:c},nil
}
// Evaluate accepts only fresh, strictly ordered measurements. Invalid or
// unavailable measurements pause new work. Existing leases are not revoked.
func(c *Controller)Evaluate(now time.Time,s Sample)Decision{
 if s.At.IsZero()||now.Before(s.At)||now.Sub(s.At)>c.cfg.MaxAge||(!c.last.IsZero()&&!s.At.After(c.last))||!percent(s.CPUPercent)||!percent(s.MemoryPercent)||!percent(s.StoragePercent){c.workers=0;c.healthy=0;return Decision{0,"UNVERIFIED_PRESSURE"}}
 c.last=s.At
 if s.CPUPercent>=c.cfg.CPU.Critical||s.MemoryPercent>=c.cfg.Memory.Critical||s.StoragePercent>=c.cfg.Storage.Critical{c.workers=0;c.healthy=0;return Decision{0,"CRITICAL_PRESSURE"}}
 if s.CPUPercent>=c.cfg.CPU.High||s.MemoryPercent>=c.cfg.Memory.High||s.StoragePercent>=c.cfg.Storage.High{if c.workers>0{c.workers--};c.healthy=0;return Decision{c.workers,"HIGH_PRESSURE"}}
 if !s.Pending{c.workers=0;c.healthy=0;return Decision{0,"IDLE"}}
 c.healthy++
 if c.healthy>=c.cfg.RecoverySamples{if c.workers<c.cfg.MaxWorkers{c.workers++};c.healthy=0}
 return Decision{c.workers,"HEALTHY"}
}
func percent(n int)bool{return n>=0&&n<=100}
