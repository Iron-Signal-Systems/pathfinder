package sensorreceiver

import (
 "context"
 "fmt"
 "log"
 "sync"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/hostcpu"
)

// A mutex protects only integer counters. No I/O, parsing or waiting
// for an available slot occurs under the admission lock.
type batchAdmission struct{
 mu sync.Mutex
 min,max,limit,busy,waiting int
 changed chan struct{}
 denied,bytes,batches int64
 lastBytes,lastBatches int64
 lastDenied int64
 pressure int
 idleSince,nextProbe time.Time
 previousRate float64
 previousLimit int
}
func newBatchAdmission(min,max int)(*batchAdmission,error){
 if min<1||max>8||min>max{return nil,fmt.Errorf("receiver concurrency must be within 1-8")}
 return &batchAdmission{min:min,max:max,limit:min,changed:make(chan struct{})},nil
}
func(a *batchAdmission)acquire()bool{
 a.mu.Lock();defer a.mu.Unlock()
 if a.busy>=a.limit{a.denied++;return false}
 a.busy++
 a.idleSince=time.Time{}
 return true
}
func(a *batchAdmission)signalLocked(){close(a.changed);a.changed=make(chan struct{})}
func(a *batchAdmission)release(){a.mu.Lock();a.busy--;a.signalLocked();a.mu.Unlock()}

// Bulk and individual requests share the same processing slots. Waiters
// never hold the admission mutex or occupy a worker while waiting.
func(a *batchAdmission) AcquireBulkMember(ctx context.Context)error{
 a.mu.Lock()
 a.waiting++
 defer func(){a.waiting--;a.mu.Unlock()}()
 for {
  if err:=ctx.Err();err!=nil{return err}
  if a.busy<a.limit{
   a.busy++;a.idleSince=time.Time{};return nil
  }
  a.denied++
  changed:=a.changed
  a.mu.Unlock()
  select{case <-ctx.Done():case <-changed:}
  a.mu.Lock()
 }
}
func(a *batchAdmission) ReleaseBulkMember(preparedBytes int64){
 if preparedBytes>0{a.completed(preparedBytes)}
 a.release()
}
func(a *batchAdmission)completed(n int64){a.mu.Lock();a.bytes+=n;a.batches++;a.mu.Unlock()}
func(a *batchAdmission)sample(now time.Time,cpu hostcpu.Sample,elapsed time.Duration){
 a.mu.Lock()
 denied:=a.denied-a.lastDenied
 bytes:=a.bytes-a.lastBytes
 batches:=a.batches-a.lastBatches
 a.lastDenied,a.lastBytes,a.lastBatches=a.denied,a.bytes,a.batches
 before:=a.limit
 if a.busy==0&&denied==0&&batches==0{
  if a.idleSince.IsZero(){a.idleSince=now}
  if now.Sub(a.idleSince)>=30*time.Second&&a.limit>a.min{a.limit--;a.idleSince=now;a.previousRate=0;a.previousLimit=0}
 }else{a.idleSince=time.Time{}}
 if (denied>0||a.waiting>0)&&cpu.Known&&cpu.Busy<75{a.pressure++}else{a.pressure=0}
 if cpu.Known&&cpu.Busy<75&&a.pressure>=2&&a.limit<a.max&&!now.Before(a.nextProbe)&&elapsed>0{
  rate:=float64(bytes)/elapsed.Seconds()
  if a.previousLimit>0&&a.limit>a.previousLimit&&rate<a.previousRate*1.03{
   a.nextProbe=now.Add(6*time.Second)
   a.previousLimit=a.limit
   a.previousRate=rate
  }else{
   a.previousLimit=a.limit;a.previousRate=rate
   a.limit++;a.nextProbe=now.Add(time.Second)
  }
  a.pressure=0
 }
 if a.limit!=before{a.signalLocked()}
 limit,busy,waiting:=a.limit,a.busy,a.waiting
 a.mu.Unlock()
 if limit!=before{log.Printf("PATHFINDER_RECEIVER_ADAPTIVE workers=%d busy=%d waiting=%d denied=%d bytes=%d cpu_percent=%.1f cpu_known=%t",limit,busy,waiting,denied,bytes,cpu.Busy,cpu.Known)}
}
func(a *batchAdmission)maintain(ctx context.Context){
 if a.min==a.max{return}
 _=hostcpu.Read()
 tick:=time.NewTicker(time.Second);defer tick.Stop()
 last:=time.Now()
 for{select{
 case <-ctx.Done():return
 case now:=<-tick.C:
  a.sample(now,hostcpu.Read(),now.Sub(last));last=now
 }}
}
