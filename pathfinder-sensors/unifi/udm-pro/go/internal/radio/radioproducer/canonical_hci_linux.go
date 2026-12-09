//go:build linux && (amd64 || arm64)

package radioproducer

import (
 "context"
 "errors"
 "fmt"
 "time"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/radio/bluetooth"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/wirelesscapture"
)

type CanonicalHCIConfig struct{
 Controller uint16
 Scope wirelesscapture.Scope
 Discovery bluetooth.Schedule
 Limits w.Limits // separate bounded capacity per transport
 FlushInterval time.Duration
}
type CanonicalHCIReport struct{
 Monitor wirelesscapture.MonitorStats
 LE,Classic SummaryStats
 // Reports in these counters were delivered by the decoder but not
 // accepted into the corresponding aggregate. Never count them as preserved.
 LERejected,ClassicRejected uint64
}
type hciMonitor func(context.Context,uint16,wirelesscapture.Scope,func(),func(wirelesscapture.Reports)error,func()error)(wirelesscapture.MonitorStats,error)

// RunCanonicalHCI uses the read-only HCI monitor as source authority,
// optionally driving the already-configured BlueZ discovery sessions.
// Monitor is bound before the scheduler can start. Scope and report kind
// come from native HCI, never the requested discovery mode or MGMT merges.
// The caller supplies independent typed custody sinks; no live transport
// permission or legacy radio lane is implied.
func RunCanonicalHCI(ctx context.Context,c CanonicalHCIConfig,open bluetooth.OpenSession,le func(w.LERecord)error,classic func(w.ClassicRecord)error,report func(CanonicalHCIReport)error)error{
 return runCanonicalHCI(ctx,c,open,le,classic,report,wirelesscapture.ObserveHCIReady)
}
func runCanonicalHCI(ctx context.Context,c CanonicalHCIConfig,open bluetooth.OpenSession,le func(w.LERecord)error,classic func(w.ClassicRecord)error,report func(CanonicalHCIReport)error,monitor hciMonitor)error{
 if ctx==nil||report==nil||monitor==nil||c.Controller==65535||c.Scope.Interface!=fmt.Sprintf("hci%d",c.Controller)||c.Scope.Sensor==""||c.Scope.Instance==""||c.Scope.WindowSeconds<1||c.Scope.WindowSeconds>3600||3600%c.Scope.WindowSeconds!=0{return errors.New("invalid canonical HCI configuration")}
 if open!=nil{if e:=c.Discovery.Validate();e!=nil{return e}}
 ll,e:=newSummaryLane(c.Limits,c.FlushInterval,le);if e!=nil{return e}
 cl,e:=newSummaryLane(c.Limits,c.FlushInterval,classic);if e!=nil{return e}
 child,cancel:=context.WithCancel(ctx);defer cancel()
 ready:=make(chan struct{})
 type outcome struct{err error;report CanonicalHCIReport}
 done:=make(chan outcome,1)
 go func(){
  var out outcome
  var laneErr error
  // Both lanes are attempted even if the other rejects a report. Fail
  // closed at the end of that native packet, with explicit accounting.
  out.report.Monitor,out.err=monitor(child,c.Controller,c.Scope,func(){close(ready)},func(r wirelesscapture.Reports)error{
   now:=time.Now()
   for _,v:=range r.LE{
    if e:=ll.add(now,v);e!=nil{out.report.LERejected+=uint64(v.Count);laneErr=errors.Join(laneErr,e)}
   }
   for _,v:=range r.Classic{
    if e:=cl.add(now,v);e!=nil{out.report.ClassicRejected+=uint64(v.Count);laneErr=errors.Join(laneErr,e)}
   }
   return laneErr
  },func()error{return errors.Join(ll.tick(time.Now()),cl.tick(time.Now()))})
  // Do not automatically retry a failed/possibly uncertain sink call.
  // Report pending in-memory summaries explicitly for failure review.
  if out.err==nil{out.err=errors.Join(ll.flush(),cl.flush())}
  out.report.LE=ll.stats();out.report.Classic=cl.stats()
  done<-out
 }()
 finish:=func(o outcome,other error)error{return errors.Join(o.err,other,report(o.report))}
 select{
 case o:=<-done:
  if ctx.Err()==nil&&o.err==nil{o.err=errors.New("HCI monitor exited before ready")}
  return finish(o,nil)
 case <-ctx.Done():cancel();return finish(<-done,nil)
 case <-ready:
 }
 if open==nil{
  select{
  case o:=<-done:if ctx.Err()==nil&&o.err==nil{o.err=errors.New("HCI monitor exited unexpectedly")};return finish(o,nil)
  case <-ctx.Done():cancel();return finish(<-done,nil)
  }
 }
 scheduler:=make(chan error,1)
 go func(){scheduler<-c.Discovery.Run(child,open)}()
 select{
 case o:=<-done:
  if ctx.Err()==nil&&o.err==nil{o.err=errors.New("HCI monitor exited unexpectedly")}
  cancel();return finish(o,<-scheduler)
 case e:=<-scheduler:
  if ctx.Err()==nil&&e==nil{e=errors.New("Bluetooth discovery scheduler exited unexpectedly")}
  cancel();return finish(<-done,e)
 }
}
