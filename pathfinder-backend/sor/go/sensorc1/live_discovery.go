package sensorc1

import(
 "os"
 "path/filepath"
 "time"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
)

// Hints only reduce redundant namespace traversal. They never authorize a
// commit, completion, or suppression of periodic READY reconciliation.
// Each side maintains its own offset; no shared A/B scheduling state.
const liveReconcileInterval=15*time.Second
type liveDiscovery struct{
 offset int64
 lastFull time.Time
 deferred bool
}
func(d *liveDiscovery)next(directory string,now time.Time)([]string,bool){
 // At startup, snapshot the complete hint prefix before scanning READY.
 // The scan covers that prefix; later hints remain visible. A partial
 // record or unsafe hint file cannot become a trusted checkpoint.
 if d.lastFull.IsZero(){
  if i,e:=os.Lstat(filepath.Join(directory,sensoringest.ReadyHintFilename));e==nil&&i.Mode().IsRegular()&&i.Mode().Perm()==0640&&i.Size()%65==0{d.offset=i.Size()}
  d.lastFull=now
  return nil,true
 }
 keys,next,available:=receiverHintKeys(directory,d.offset)
 d.offset=next
 // Deferred B work has no new receiver hint when A commits. Retry it
 // using authoritative reconciliation on the next ordinary poll.
 if !available||d.deferred||now.Sub(d.lastFull)>=liveReconcileInterval{
  d.lastFull=now
  return nil,true
 }
 return keys,false
}
