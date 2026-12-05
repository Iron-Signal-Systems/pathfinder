package sensorc1

// RP2 is offline development custody preparation. No SQL, services, live
// receiver or RP1 files are modified. Original batch membership is preserved.
import (
 "bytes"
 "compress/gzip"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "hash"
 "io"
 "os"
 "path/filepath"
 "strings"
 "sync"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
)

type RP2SegmentStats struct {
 Path string
 Records int64
 SourceStoredBytes, TargetStoredBytes int64
 Conversion *observationv6.ConversionStats
}
type RP2Report struct {
 SourceManifest, TargetManifest string
 Files, Batches int
 Records int64
 Segments []RP2SegmentStats
}
type rp2ContextReader struct { ctx context.Context; r io.Reader }
func (r rp2ContextReader) Read(p []byte)(int,error){
 if err:=r.ctx.Err();err!=nil{return 0,err}
 return r.r.Read(p)
}

// Split the new byte stream at the EXACT source record-count boundaries.
// Buffering is bounded: hash incremental bytes, never store a segment in RAM.
type rp2BatchSink struct{
 source []LocalFrozenBatch
 target []LocalFrozenBatch
 h hash.Hash
 rows, size int
}
func (s *rp2BatchSink) Write(p []byte)(int,error){
 original:=len(p)
 for len(p)>0{
  if len(s.target)>=len(s.source){return original-len(p),errors.New("RP2: extra records")}
  n:=bytes.IndexByte(p,'\n')
  complete:=n>=0
  if complete{n++}else{n=len(p)}
  if n>FrozenChunkBytes-s.size{return original-len(p),errors.New("RP2: converted batch exceeds wire limit")}
  s.h.Write(p[:n]);s.size+=n;p=p[n:]
  if complete{
   s.rows++
   if s.rows==s.source[len(s.target)].Records{
    s.target=append(s.target,LocalFrozenBatch{SHA256:hex.EncodeToString(s.h.Sum(nil)),Bytes:s.size,Records:s.rows})
    s.rows,s.size=0,0;s.h.Reset()
   }
  }
 }
 return original,nil
}
func rp2ConvertSegment(ctx context.Context,source,target,sensorUUID string,s LocalFrozenSegment)(LocalFrozenSegment,RP2SegmentStats,error){
 var zero LocalFrozenSegment
 stats:=RP2SegmentStats{Path:s.RelativePath,Records:s.Records,SourceStoredBytes:s.StoredBytes}
 src,dst:=filepath.Join(source,s.RelativePath),filepath.Join(target,s.RelativePath)
 stream,err:=frozenStream(source,src);if err!=nil{return zero,stats,err}
 if !strings.HasSuffix(src,".jsonl.gz"){return zero,stats,errors.New("RP2: sealed gzip required")}
 if stream!=sensoringest.Observations&&stream!=sensoringest.Conntrack{return zero,stats,errors.New("RP2: unexpected source stream")}
 if stream==sensoringest.Observations&&s.SchemaVersion!=""&&s.SchemaVersion!="5"{return zero,stats,errors.New("RP2: expected V5 source")}
 if resolved,e:=filepath.EvalSymlinks(src);e!=nil||resolved!=src{return zero,stats,errors.New("RP2: noncanonical source path")}
 before,err:=os.Lstat(src);if err!=nil{return zero,stats,err}
 if !before.Mode().IsRegular()||before.Size()!=s.StoredBytes{return zero,stats,errors.New("RP2: source metadata mismatch")}
 in,err:=os.Open(src);if err!=nil{return zero,stats,err};defer in.Close()
 opened,err:=in.Stat();if err!=nil||!os.SameFile(before,opened)||!before.ModTime().Equal(opened.ModTime())||opened.Size()!=s.StoredBytes{return zero,stats,errors.New("RP2: source replaced")}
 if err=os.MkdirAll(filepath.Dir(dst),0700);err!=nil{return zero,stats,err}
 out,err:=os.OpenFile(dst,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600);if err!=nil{return zero,stats,err};defer out.Close()
 sourceHash,targetHash:=sha256.New(),sha256.New()
 input:=io.TeeReader(rp2ContextReader{ctx,in},sourceHash)
 output:=io.MultiWriter(out,targetHash)
 result:=s
 if stream==sensoringest.Observations{
  reader,e:=gzip.NewReader(input);if e!=nil{return zero,stats,e};defer reader.Close()
  writer:=gzip.NewWriter(output)
  sink:=&rp2BatchSink{source:s.Batches,h:sha256.New()}
  converted,e:=observationv6.ConvertArchive(rp2ContextReader{ctx,reader},io.MultiWriter(writer,sink))
  if e!=nil{return zero,stats,e}
  if e=writer.Close();e!=nil{return zero,stats,e}
  if converted.Records!=uint64(s.Records)||len(sink.target)!=len(s.Batches)||sink.rows!=0||sink.size!=0{return zero,stats,errors.New("RP2: batch membership mismatch")}
  result.SchemaVersion="6";result.Batches=sink.target
  stats.Conversion=&converted
 }else{
  if _,err=io.Copy(output,input);err!=nil{return zero,stats,err}
 }
 if got:=hex.EncodeToString(sourceHash.Sum(nil));got!=s.SHA256{return zero,stats,errors.New("RP2: source stored SHA256 mismatch")}
 after,err:=os.Lstat(src);if err!=nil||!os.SameFile(opened,after)||!opened.ModTime().Equal(after.ModTime())||opened.Size()!=after.Size(){return zero,stats,errors.New("RP2: source changed during conversion")}
 info,err:=out.Stat();if err!=nil{return zero,stats,err}
 result.StoredBytes=info.Size();result.SHA256=hex.EncodeToString(targetHash.Sum(nil));stats.TargetStoredBytes=info.Size()
 if stream==sensoringest.Conntrack&&result.SHA256!=s.SHA256{return zero,stats,errors.New("RP2: unchanged stream digest mismatch")}
 if stream==sensoringest.Observations{
  for i:=range result.Batches{
   b:=&result.Batches[i]
   b.WireID=fmt.Sprintf("frozen-v1-%s-%04d",result.SHA256[:32],i+1)
   b.UUID=sensorsor.ID("frozen-import-batch-v1",sensorUUID,string(stream),b.WireID)
  }
 }
 if err=out.Chmod(0444);err!=nil{return zero,stats,err}
 if err=out.Sync();err!=nil{return zero,stats,err}
 if err=out.Close();err!=nil{return zero,stats,err}
 return result,stats,nil
}
func rp2WriteJSON(path string,v any)error{
 raw,err:=json.Marshal(v);if err!=nil{return err}
 f,err:=os.OpenFile(path,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600);if err!=nil{return err};defer f.Close()
 if _,err=f.Write(append(raw,'\n'));err!=nil{return err}
 if err=f.Chmod(0444);err!=nil{return err}
 if err=f.Sync();err!=nil{return err}
 return f.Close()
}
func rp2SyncDir(path string)error{
 f,err:=os.Open(path);if err!=nil{return err};defer f.Close()
 return f.Sync()
}

// ConvertRP2Archive takes a previously SHA-pinned source roster. Destination
// must be a new sibling tree on operator-approved storage. On any error the
// private partial output remains explicitly INCOMPLETE, never READY.
func ConvertRP2Archive(ctx context.Context,source,destination string,roster LocalFrozenRoster,workers int,progress func(RP2SegmentStats))(RP2Report,error){
 var report RP2Report
 if ctx==nil||workers<1||workers>8||!filepath.IsAbs(source)||!filepath.IsAbs(destination)||filepath.Clean(source)!=source||filepath.Clean(destination)!=destination||source==destination||strings.HasPrefix(destination,source+string(os.PathSeparator))||strings.HasPrefix(source,destination+string(os.PathSeparator)){
  return report,errors.New("RP2: disjoint canonical absolute roots and 1..8 workers required")
 }
 for _,p:=range []string{source,filepath.Dir(destination)}{
  r,e:=filepath.EvalSymlinks(p);if e!=nil||r!=p{return report,errors.New("RP2: noncanonical root or parent")}
 }
 if _,err:=validateLocalFrozenInventory(ctx,source,roster,roster.ManifestSHA256);err!=nil{return report,err}
 // Validate every source type before creating anything.
 for _,s:=range roster.Segments{
  stream,e:=frozenStream(source,filepath.Join(source,s.RelativePath))
  if e!=nil||!strings.HasSuffix(s.RelativePath,".jsonl.gz")||(stream!=sensoringest.Observations&&stream!=sensoringest.Conntrack)||(stream==sensoringest.Observations&&s.SchemaVersion!=""&&s.SchemaVersion!="5"){return report,errors.New("RP2: unsupported source profile")}
 }
 if err:=os.Mkdir(destination,0700);err!=nil{return report,err}
 incomplete:=filepath.Join(destination,"INCOMPLETE")
 if err:=os.WriteFile(incomplete,[]byte("RP2 archive preparation; only the completion filename indicates success; not canonical acceptance\n"),0600);err!=nil{return report,err}
 target:=filepath.Join(destination,"sealed")
 if err:=os.Mkdir(target,0700);err!=nil{return report,err}
 result:=roster
 result.Segments=make([]LocalFrozenSegment,len(roster.Segments))
 report=RP2Report{SourceManifest:roster.ManifestSHA256,Files:roster.Files,Batches:roster.Batches,Records:roster.Records,Segments:make([]RP2SegmentStats,len(roster.Segments))}
 ctx,cancel:=context.WithCancel(ctx);defer cancel()
 jobs:=make(chan int);var wg sync.WaitGroup;var mu sync.Mutex;var firstErr error
 for i:=0;i<workers;i++{
  wg.Add(1)
  go func(){
   defer wg.Done()
   for n:=range jobs{
    segment,stats,e:=rp2ConvertSegment(ctx,source,target,roster.SensorUUID,roster.Segments[n])
    if e!=nil{mu.Lock();if firstErr==nil{firstErr=fmt.Errorf("%s: %w",roster.Segments[n].RelativePath,e);cancel()};mu.Unlock();return}
    result.Segments[n]=segment;report.Segments[n]=stats
    if progress!=nil{mu.Lock();progress(stats);mu.Unlock()}
   }
  }()
 }
send:
 for n:=range roster.Segments{select{case <-ctx.Done():break send;case jobs<-n:}}
 close(jobs);wg.Wait()
 if firstErr!=nil{return report,firstErr}
 if err:=ctx.Err();err!=nil{return report,err}
 summary:=FrozenSummary{StoredSHA256:map[string]string{}}
 for _,s:=range result.Segments{summary.StoredSHA256[s.RelativePath]=s.SHA256}
 var err error
 result.ManifestSHA256,err=FrozenArchiveFingerprint(summary);if err!=nil{return report,err}
 report.TargetManifest=result.ManifestSHA256
 if _,err=validateLocalFrozenInventory(ctx,target,result,result.ManifestSHA256);err!=nil{return report,err}
 // Re-read the new sealed bytes against the exact generated batch pins.
 for _,s:=range result.Segments{
  stream,e:=frozenStream(target,filepath.Join(target,s.RelativePath));if e!=nil{return report,e}
  if e=readLocalFrozenSegmentOwned(ctx,target,s,stream,func(j localRawBatch)error{return nil},nil,true);e!=nil{return report,e}
 }
 raw,err:=json.Marshal(result);if err!=nil{return report,err}
 if len(raw)+1>LocalRosterMaxBytes{return report,errors.New("RP2: roster exceeds limit")}
 if err=rp2WriteJSON(filepath.Join(destination,"roster.json"),result);err!=nil{return report,err}
 if err=rp2WriteJSON(filepath.Join(destination,"conversion-report.json"),report);err!=nil{return report,err}
 // Seal directories after all files and independent digest checks complete.
 if err=filepath.WalkDir(target,func(p string,d os.DirEntry,e error)error{
  if e!=nil{return e};if d.IsDir(){if e=os.Chmod(p,0555);e!=nil{return e};return rp2SyncDir(p)};return nil
 });err!=nil{return report,err}
 if err=rp2SyncDir(destination);err!=nil{return report,err}
 if err=rp2SyncDir(filepath.Dir(destination));err!=nil{return report,err}
 // The last operation publishes the completion marker atomically.
 if err=os.Rename(incomplete,filepath.Join(destination,"CONVERSION_COMPLETE"));err!=nil{return report,err}
 if err=rp2SyncDir(destination);err!=nil{return report,err}
 return report,nil
}
