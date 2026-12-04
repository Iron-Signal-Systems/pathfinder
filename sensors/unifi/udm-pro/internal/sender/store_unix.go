//go:build linux || freebsd || darwin

package sender

import (
 "errors"
 "math"
 "os"
 "strings"
 "github.com/Iron-Signal-Systems/pathfinder/sensors/unifi/udm-pro/internal/storage"
)

// ProducerStore bridges the existing producer record interface and the
// independent managed writer. It never calls the sender transport or
// legacy retention. Storage health names refer to local active/released
// artifacts, not receiver acknowledgement or all sender backlog.
type ProducerStore struct{ writer *ActiveWriter }
func NewProducerStore(w *ActiveWriter)(*ProducerStore,error){
 if w==nil{return nil,errors.New("sender: missing producer writer")}
 return &ProducerStore{writer:w},nil
}
func(s *ProducerStore) Write(b []byte)(int,error){return s.writer.Write(b)}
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
