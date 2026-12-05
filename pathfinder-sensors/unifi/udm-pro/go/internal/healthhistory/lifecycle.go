package healthhistory

import "time"

// Optional additive schema-2 metadata. Absence means historical reporting
// with no explicit lifecycle proof; legacy qualification remains unchanged.
type ProducerLifecycle struct{
 Stream string `json:"stream"`
 State string `json:"state"`
 Since time.Time `json:"since"`
 PressureRetries uint64 `json:"pressure_retries"`
 PressureExpired uint64 `json:"pressure_expired"`
}
const(
 ProducerStarting="starting"
 ProducerRunning="running"
 ProducerStopped="stopped"
 ProducerFailed="failed"
)
// A lifecycle-bearing snapshot must contain exactly one valid state for
// the requested producer. Only continuously running covers the interval;
// terminal reports conservatively do not qualify their trailing interval.
func lifecycleCovers(r Report,stream string,start time.Time)bool{
 if r.ProducerLifecycle==nil{return true}
 found:=false
 for _,l:=range r.ProducerLifecycle{
  if l.Stream!=stream{continue}
  if found||l.State!=ProducerRunning||l.Since.IsZero()||l.Since.After(start)||l.Since.After(r.ObservedAt){return false}
  found=true
 }
 return found
}
