//go:build linux || freebsd || darwin

package sender

import (
 "context"
 "errors"
 "path/filepath"
 "sync"
 "time"
)

type RolloverConfig struct{
 Interval time.Duration
 MaxReleasesPerIteration int
 // Zero keeps legacy receipt retention. Positive enables bounded managed
 // receipt reclamation before every independent handoff iteration.
 MaxReceiptsPerIteration int
 // Called from independent lanes; callback must be concurrency-safe
 // and must not block collection. A nil error means handoff completed.
 Report func(RolloverEvent)
}
type RolloverEvent struct{
 Stream string
 Moved int
 ReceiptsReclaimed int
 Err error
}

// RunRollover runs independent producer handoff lanes. Each lane processes
// only its bounded released snapshot, never another producer's active data.
// Periodic rollover and delivery are independent. Capacity errors retain
// source releases for retry. On cancellation an admitted iteration drains.
func(p *Pool) RunRollover(ctx context.Context,c RolloverConfig,lanes ...*ReleaseSpool)error{
 if ctx==nil||c.Interval<=0||c.MaxReleasesPerIteration<1||c.MaxReceiptsPerIteration<0||len(lanes)<1||len(lanes)>4{
  return errors.New("sender: invalid rollover configuration")
 }
 roots:=map[string]bool{}
 streams:=map[string]bool{}
 sensor:=""
 for _,s:=range lanes{
  if s==nil||roots[s.root]||streams[s.stream]||s.root==p.root{return errors.New("sender: duplicate or invalid rollover lane")}
  // Resolve aliases and reject nesting in either direction; only independent
  // directories can have independent storage ownership.
  real,err:=filepath.EvalSymlinks(s.root);if err!=nil||real!=s.root{return errors.New("sender: unsafe release root")}
  poolRoot,err:=filepath.EvalSymlinks(p.root);if err!=nil||poolRoot!=p.root{return errors.New("sender: unsafe pool root")}
  if overlaps(s.root,p.root){return errors.New("sender: overlapping custody roots")}
  for r:=range roots{if overlaps(s.root,r){return errors.New("sender: overlapping release roots")}}
  if sensor!=""&&sensor!=s.sensor{return errors.New("sender: mixed sensor lanes")}
  sensor=s.sensor;roots[s.root]=true;streams[s.stream]=true
 }
 p.mu.Lock()
 if p.lock==nil||p.rolling{p.mu.Unlock();return errors.New("sender: rollover pool not available")}
 p.rolling=true;p.mu.Unlock()
 defer func(){p.mu.Lock();p.rolling=false;p.mu.Unlock()}()
 var wg sync.WaitGroup
 for _,lane:=range lanes{
  wg.Add(1)
  go func(s *ReleaseSpool){
   defer wg.Done()
   ticker:=time.NewTicker(c.Interval);defer ticker.Stop()
   for {
    if ctx.Err()!=nil{return}
    reclaimed:=0
    var compactErr error
    if c.MaxReceiptsPerIteration>0{reclaimed,compactErr=p.CompactReceipts(s,c.MaxReceiptsPerIteration)}
    n,err:=s.handoffContext(ctx,p,c.MaxReleasesPerIteration)
    if c.Report!=nil{c.Report(RolloverEvent{Stream:s.stream,Moved:n,ReceiptsReclaimed:reclaimed,Err:errors.Join(compactErr,err)})}
    select{case <-ctx.Done():return;case <-ticker.C:}
   }
  }(lane)
 }
 wg.Wait()
 return nil
}
func overlaps(a,b string)bool{
 if a==b{return true}
 isChild:=func(parent,child string)bool{
  r,err:=filepath.Rel(parent,child)
  return err==nil&&r!=".."&&r!="."&&len(r)>0&&!(len(r)>=3&&r[:3]=="../")
 }
 return isChild(a,b)||isChild(b,a)
}
