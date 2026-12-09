//go:build linux && (amd64 || arm64)

package wifi

import (
 "context"
 "errors"
 "fmt"
 "time"
)

type Schedule struct {
 Interval time.Duration
 OperationTimeout time.Duration
 Passive bool
 // MaxCycles=0 runs until cancelled; diagnostics must bound this separately.
 MaxCycles uint64
}

type Cycle struct {
 StartedAt time.Time `json:"started_at"`
 FinishedAt time.Time `json:"finished_at"`
 InterfaceIndex uint32 `json:"interface_index"`
 Scan *ScanResult `json:"scan"`
 ScanError string `json:"scan_error,omitempty"`
 Dump DumpStats `json:"dump"`
 DumpError string `json:"dump_error,omitempty"`
 WithSignal uint64 `json:"with_signal"`
 WithAge uint64 `json:"with_age"`
 WithBootTime uint64 `json:"with_boot_time"`
 WithIE uint64 `json:"with_ie"`
 MalformedIE uint64 `json:"malformed_ie"`
 // Age is a kernel cache measurement, never exact attribution to this scan.
 AgeAtMostInterval uint64 `json:"age_at_most_interval"`
 AgeAboveInterval uint64 `json:"age_above_interval"`
 AgeUnknown uint64 `json:"age_unknown"`
}

type ScanFunc func(context.Context,uint32)(ScanResult,error)
type CacheFunc func(context.Context,uint32,func(BSS)error)(DumpStats,error)
type InterfaceFunc func()(uint32,error)

func (s Schedule) Validate()error{
 if s.Interval<time.Second||s.Interval>24*time.Hour||s.OperationTimeout<time.Second||s.OperationTimeout>time.Minute{return errors.New("invalid Wi-Fi schedule")}
 return nil
}

func (s Schedule) Run(ctx context.Context,resolve InterfaceFunc,scan ScanFunc,cache CacheFunc,report func(Cycle)error)error{
 return s.run(ctx,resolve,scan,cache,report,waitInterval)
}
func waitInterval(ctx context.Context,d time.Duration)error{
 t:=time.NewTimer(d);defer t.Stop()
 select{case <-ctx.Done():return ctx.Err();case <-t.C:return nil}
}

// run performs serial cycles, waiting an entire interval after completion.
// No catch-up burst after a slow or failed scan. Cache acquisition continues
// after a scan failure, with the error explicitly included in the same cycle.
// A failure of the report sink terminates the worker, not a silent discard.
func(s Schedule)run(ctx context.Context,resolve InterfaceFunc,scan ScanFunc,cache CacheFunc,report func(Cycle)error,wait func(context.Context,time.Duration)error)error{
 if err:=s.Validate();err!=nil{return err}
 if resolve==nil||cache==nil||report==nil||(s.Passive&&scan==nil){return errors.New("missing Wi-Fi acquisition function")}
 for n:=uint64(0);ctx.Err()==nil&&(s.MaxCycles==0||n<s.MaxCycles);n++{
  c:=Cycle{StartedAt:time.Now().UTC()}
  index,err:=resolve()
  c.InterfaceIndex=index
  if err!=nil||index==0{
   if err==nil{err=errors.New("invalid interface index")}
   c.DumpError=fmt.Sprintf("interface unavailable: %v",err)
  }else{
   if s.Passive{
    op,cancel:=context.WithTimeout(ctx,s.OperationTimeout)
    result,e:=scan(op,index);cancel()
    c.Scan=&result
    if e!=nil{c.ScanError=e.Error()}
   }
   if ctx.Err()==nil{
    op,cancel:=context.WithTimeout(ctx,s.OperationTimeout)
    stats,e:=cache(op,index,func(b BSS)error{
     if b.InterfaceIndex!=index{return errors.New("BSS interface changed during dump")}
     if b.SignalMBM!=nil||b.SignalUnspecified!=nil{c.WithSignal++}
     if b.LastSeenBootNS!=nil{c.WithBootTime++}
     if b.SeenMSAgo!=nil{
      c.WithAge++
      if time.Duration(*b.SeenMSAgo)*time.Millisecond<=s.Interval{c.AgeAtMostInterval++}else{c.AgeAboveInterval++}
     }else{c.AgeUnknown++}
     if b.InformationElements!=nil||b.BeaconElements!=nil{c.WithIE++}
     if (b.InformationElements!=nil&&b.InformationElements.State!="complete")||(b.BeaconElements!=nil&&b.BeaconElements.State!="complete"){c.MalformedIE++}
     return nil
    })
    cancel()
    c.Dump=stats
    if e!=nil{c.DumpError=e.Error()}else if !stats.Complete{c.DumpError="incomplete cache dump"}
   }else{c.DumpError="cache skipped on cancellation"}
  }
  c.FinishedAt=time.Now().UTC()
  if err:=report(c);err!=nil{return err}
  if s.MaxCycles!=0&&n+1>=s.MaxCycles{return nil}
  if err:=wait(ctx,s.Interval);err!=nil{
   if ctx.Err()!=nil&&errors.Is(err,ctx.Err()){return nil}
   return err
  }
 }
 return nil
}
