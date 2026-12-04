//go:build linux || freebsd || darwin

package sender

import (
 "errors"
 "context"
 "time"
 "sync/atomic"
 "math"
 "os"
 "strings"
 "github.com/Iron-Signal-Systems/pathfinder/sensors/unifi/udm-pro/internal/storage"
)

// ProducerStore bridges the existing producer record interface and the
// independent managed writer. It never calls the sender transport or
// legacy retention. Storage health names refer to local active/released
// artifacts, not receiver acknowledgement or all sender backlog.
type ProducerStore struct{
 writer *ActiveWriter
 retryContext context.Context
 retryLimit,retryInterval time.Duration
 pressureRetries,pressureExpired atomic.Uint64
}
func NewProducerStore(w *ActiveWriter)(*ProducerStore,error){
 if w==nil{return nil,errors.New("sender: missing producer writer")}
 return &ProducerStore{writer:w},nil
}
// NewRetryingProducerStore adds bounded capacity admission waiting, not
// another record queue. Context is fixed before producer startup.
func NewRetryingProducerStore(w *ActiveWriter,ctx context.Context,limit,interval time.Duration)(*ProducerStore,error){
 if w==nil||ctx==nil||limit<=0||interval<=0||interval>limit{return nil,errors.New("sender: invalid producer retry policy")}
 return &ProducerStore{writer:w,retryContext:ctx,retryLimit:limit,retryInterval:interval},nil
}
func(s *ProducerStore) Write(b []byte)(int,error){
 if s.retryContext==nil{return s.writer.Write(b)}
 return retryUnacceptedWithWake(s.retryContext,s.retryLimit,s.retryInterval,b,func(b []byte)(int,error,<-chan struct{}){
  var wake <-chan struct{}
  n,err:=s.writer.writeRecord(b,&wake)
  return n,err,wake
 },func(err error)bool{
  if !errors.Is(err,ErrSpoolCapacity)&&!errors.Is(err,ErrVolumeCapacity){return false}
  s.writer.mu.Lock();defer s.writer.mu.Unlock()
  return s.writer.lock!=nil&&!s.writer.poisoned
 },func(){s.pressureRetries.Add(1)},func(){s.pressureExpired.Add(1)})
}
type PressureStats struct{Retries,Expired uint64}
func(s *ProducerStore) PressureStats()PressureStats{return PressureStats{s.pressureRetries.Load(),s.pressureExpired.Load()}}

func(s *ProducerStore) Close()error{return s.writer.Close()}
func(s *ProducerStore) Stats()storage.Stats{
 state:=s.writer.Stats()
 stats:=storage.Stats{ActiveBytes:uint64(state.Bytes+state.PendingBytes),CompressionMode:"managed_release"}
 lane:=s.writer.spool
 lock,err:=lane.lock(".release-lock",false)
 if err!=nil{stats.CompressionMode="managed_release_stats_unavailable";return stats}
 defer lock.Close()
 entries,err:=os.ReadDir(lane.root)
 if err!=nil{stats.CompressionMode="managed_release_stats_unavailable";return stats}
 for _,e:=range entries{
  if !strings.HasSuffix(e.Name(),".release"){continue}
  info,err:=e.Info()
  if err!=nil||!info.Mode().IsRegular()||info.Size()<0||uint64(info.Size())>math.MaxUint64-stats.CompletedBytes{
   return storage.Stats{ActiveBytes:uint64(state.Bytes+state.PendingBytes),CompressionMode:"managed_release_stats_unavailable"}
  }
  stats.CompletedBytes+=uint64(info.Size());stats.CompletedSegments++;stats.RawCompletedSegments++
 }
 return stats
}
var _ storage.RecordStore=(*ProducerStore)(nil)
