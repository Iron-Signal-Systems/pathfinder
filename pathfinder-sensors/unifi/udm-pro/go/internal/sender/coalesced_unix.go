//go:build linux || freebsd || darwin

package sender

import (
 "errors"
 "io"
 "time"
 v7 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv7"
 protocol "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationprotocol"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/storage"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
)

const NativeWriteGroupRecords = 64
const MinNativeWriteBytes = 4 << 10
const MaxNativeWriteBytes = 256 << 10

// WriteNativeObservations is the typed native encoder boundary. Each
// accepted record has completed its filesystem write, not merely entered
// a userspace buffer. Records are consumed (native encoding mutates them).
// Return exact written and admission-expired counts, even on later failure.
func(s *ProducerStore) WriteNativeObservations(records []v6.Record,at []time.Time,scratch []byte,target int)([]byte,int,int,error){
 return s.writeNativeGroup(records,at,scratch,target,v6.Version,func(dst []byte,i int)([]byte,error){return v6.AppendNative(dst,&records[i],at[i])})
}

// The shared coalescing path preserves count/time rollover, byte ceilings,
// admission retries and partial-write accounting for the V7 candidate.
func(s *ProducerStore) WriteNativeV7Observations(records []v6.Record,controls []*protocol.ControlEvidence,at []time.Time,scratch []byte,target int)([]byte,int,int,error){
 if len(controls)!=len(records){return scratch[:0],0,0,errors.New("sender: invalid V7 control group")}
 return s.writeNativeGroup(records,at,scratch,target,v7.Version,func(dst []byte,i int)([]byte,error){return v7.AppendNativeControl(dst,&records[i],controls[i],at[i])})
}
func(s *ProducerStore) writeNativeGroup(records []v6.Record,at []time.Time,scratch []byte,target int,version string,encode func([]byte,int)([]byte,error))([]byte,int,int,error){
 w:=s.writer
 if w.spool.stream!="observations"||w.spool.version!=version||!w.cfg.RecordTimeOnly||w.cfg.PipelineReleases||
 target<MinNativeWriteBytes||target>MaxNativeWriteBytes||len(records)==0||len(records)>NativeWriteGroupRecords||len(at)!=len(records){
  return scratch[:0],0,0,errors.New("sender: invalid native observation coalescing")
 }
 var ends [NativeWriteGroupRecords]int
 accepted,expired,used:=0,0,0
 scratch=scratch[:0]
 flush:=func(data []byte)error{
  n,d,e:=s.writePreparedRuns(data,ends[:used]);accepted+=n;expired+=d;return e
 }
 for i:=range records{
  prior:=len(scratch)
  data,err:=encode(scratch,i);if err!=nil{return scratch[:0],accepted,expired,err}
  data=append(data,'\n')
  if len(data)-prior<2||len(data)-prior>MaxManagedRecordBytes+1||len(data)-prior>w.cfg.MaxBytes{
   return data[:0],accepted,expired,errors.New("sender: invalid native record boundary")
  }
  // Keep groups within target; one individually bounded larger record
  // is written alone. Only the crossing record needs a second copy.
  if prior>0&&len(data)>target{
   if e:=flush(data[:prior]);e!=nil{return data[:0],accepted,expired,e}
   data=data[:copy(data,data[prior:])];used=0
  }
  scratch=data;ends[used]=len(scratch);used++
  if len(scratch)>=target||i==len(records)-1{
   if e:=flush(scratch);e!=nil{return scratch[:0],accepted,expired,e}
   scratch=scratch[:0];used=0
  }
 }
 return scratch,accepted,expired,nil
}

// Retain exact encoded bytes across retries. A capacity timeout drops
// only the first unaccepted record under the existing bounded admission
// policy, then attempts the remaining suffix. A partial I/O error is
// terminal, and the uncertain source remains for recovery.
func(s *ProducerStore) writePreparedRuns(data []byte,ends []int)(int,int,error){
 accepted,expired,index,offset:=0,0,0,0
 for index<len(ends){
  write:=func()(int,error,<-chan struct{}){
   n,e:=s.writer.writePreparedRun(data,ends[index:],offset);return n,e,nil
  }
  var n int;var err error
  if s.retryContext==nil{n,err,_=write()}else{
   n,err=retryAdmission(s.retryContext,s.retryLimit,s.retryInterval,-1,write,func(e error)bool{
    if !errors.Is(e,ErrSpoolCapacity)&&!errors.Is(e,ErrVolumeCapacity){return false}
    s.writer.mu.Lock();defer s.writer.mu.Unlock()
    return s.writer.lock!=nil&&!s.writer.poisoned
   },func(){s.pressureRetries.Add(1)},func(){s.pressureExpired.Add(1)})
  }
  if errors.Is(err,storage.ErrAdmissionTimeout){expired++;index++;offset=ends[index-1];continue}
  if err!=nil{return accepted,expired,err}
  if n<=0||n>len(ends)-index{return accepted,expired,io.ErrShortWrite}
  accepted+=n;index+=n;offset=ends[index-1]
 }
 return accepted,expired,nil
}

func(w *ActiveWriter) writePreparedRun(data []byte,ends []int,offset int)(int,error){
 w.mu.Lock();defer w.mu.Unlock()
 if w.lock==nil||w.poisoned||!w.cfg.RecordTimeOnly||w.cfg.PipelineReleases{return 0,errors.New("sender: coalesced writer not available")}
 if len(ends)==0||offset<0||ends[0]<=offset||ends[0]>len(data){return 0,errors.New("sender: invalid native run")}
 first:=ends[0]-offset
 if first<2||first>w.cfg.MaxBytes||first>MaxManagedRecordBytes+1||data[ends[0]-1]!='\n'{return 0,errors.New("sender: invalid prepared record boundary")}
 if err:=w.prepareSerialLocked(first,time.Now());err!=nil{return 0,err}
 take,stop:=0,offset
 for _,end:=range ends{
  if end<=stop||end>len(data)||end-stop<2||end-stop>MaxManagedRecordBytes+1||data[end-1]!='\n'{return 0,errors.New("sender: invalid native run boundary")}
  if take>=w.cfg.MaxRecords-w.count||end-offset>w.cfg.MaxBytes-w.size{break}
  take++;stop=end
 }
 if take==0{return 0,errors.New("sender: no native record fits admitted batch")}
 payload:=data[offset:stop]
 w.payloadWrites++
 n,err:=w.file.Write(payload)
 if err!=nil||n!=len(payload){w.poisoned=true;if err==nil{err=io.ErrShortWrite};return 0,err}
 w.acceptRecords(payload,take)
 return take,nil
}
