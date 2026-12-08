//go:build linux || freebsd || darwin

package sender

import (
 "errors"
 "context"
 "time"
 "sync/atomic"
 "math"
 "io"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wireless"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
 v7 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv7"
 protocol "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationprotocol"
 "os"
 "strings"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/storage"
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
 if err:=s.writer.validateRecord(b);err!=nil{return 0,err}
 return s.writePrepared(b)
}
// WriteNativeObservation is the typed managed V6 trust boundary. Only the
// canonical encoder constructs the line passed to private prepared admission.
// Caller owns scratch and record until return; retry never re-encodes or
// repeats syntax validation. Arbitrary byte writers still validate once.
func(s *ProducerStore) WriteNativeObservation(r *v6.Record,at time.Time,scratch []byte)([]byte,error){
 if s.writer.spool.stream!="observations"||s.writer.spool.version!=v6.Version{return scratch,errors.New("sender: native observation on wrong lane")}
 b,err:=v6.AppendNative(scratch[:0],r,at);if err!=nil{return scratch,err}
 b=append(b,'\n')
 n,err:=s.writePrepared(b)
 if err==nil&&n!=len(b){err=io.ErrShortWrite}
 return b,err
}
// WriteNativeV7Observation owns only a local candidate lane. Retry uses
// the same encoded bytes; native packing consumes the caller's record.
func(s *ProducerStore) WriteNativeV7Observation(r *v6.Record,control *protocol.ControlEvidence,at time.Time,scratch []byte)([]byte,error){
 if s.writer.spool.stream!="observations"||s.writer.spool.version!=v7.Version{return scratch,errors.New("sender: V7 observation on wrong lane")}
 b,err:=v7.AppendNativeControl(scratch[:0],r,control,at);if err!=nil{return scratch,err}
 b=append(b,'\n');n,err:=s.writePrepared(b)
 if err==nil&&n!=len(b){err=io.ErrShortWrite}
 return b,err
}
// Radio evidence remains in its own immutable local custody lane. The
// encoder validates once, and admission retries reuse the exact bytes.
func(s *ProducerStore) WriteWiFi(r wireless.WiFiRecord,scratch []byte)([]byte,error){
 if s.writer.spool.stream!=wireless.WiFiStream||s.writer.spool.version!=wireless.Version||s.writer.spool.sensor!=r.SensorID{return scratch,ErrConflict}
 b,err:=wireless.AppendWiFi(scratch[:0],r);if err!=nil{return scratch,err}
 return s.writeWirelessPrepared(b)
}
func(s *ProducerStore) WriteBluetooth(r wireless.BluetoothRecord,scratch []byte)([]byte,error){
 if s.writer.spool.stream!=wireless.BluetoothStream||s.writer.spool.version!=wireless.Version||s.writer.spool.sensor!=r.SensorID{return scratch,ErrConflict}
 b,err:=wireless.AppendBluetooth(scratch[:0],r);if err!=nil{return scratch,err}
 return s.writeWirelessPrepared(b)
}
func(s *ProducerStore) writeWirelessPrepared(b []byte)([]byte,error){
 b=append(b,'\n')
 if len(b)>s.writer.cfg.MaxBytes||len(b)>MaxManagedRecordBytes+1{return b,errors.New("sender: wireless record exceeds lane bound")}
 n,err:=s.writePrepared(b);if err==nil&&n!=len(b){err=io.ErrShortWrite}
 return b,err
}
func(s *ProducerStore) writePrepared(b []byte)(int,error){
 if s.retryContext==nil{return s.writer.writePreparedRecord(b,nil)}
 return retryUnacceptedWithWake(s.retryContext,s.retryLimit,s.retryInterval,b,func(b []byte)(int,error,<-chan struct{}){
  var wake <-chan struct{}
  n,err:=s.writer.writePreparedRecord(b,&wake)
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
