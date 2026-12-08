//go:build linux || freebsd || darwin

package sender

import (
 "bufio"
 "bytes"
 "compress/gzip"
 "crypto/sha256"
 "encoding/binary"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "os"
 "syscall"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
)

// The streamed proof operates on a single open, immutable source. The
// descriptor and size are checked before reading any payload, with no
// allocation proportional to the complete batch size.
func(s *ReleaseSpool) openReleaseStream(key string)(*os.File,Release,int64,os.FileInfo,error){
 var r Release
 if !validDigest(key){return nil,r,0,nil,ErrConflict}
 f,err:=os.OpenFile(s.path(key),os.O_RDONLY|syscall.O_NOFOLLOW,0);if err!=nil{return nil,r,0,nil,err}
 fail:=func(e error)(*os.File,Release,int64,os.FileInfo,error){f.Close();return nil,Release{},0,nil,e}
 info,err:=f.Stat();if err!=nil{return fail(err)}
 if !info.Mode().IsRegular()||info.Size()<5||info.Size()>int64(MaxManagedBatchBytes)+poolMetaLimit+4{return fail(ErrConflict)}
 var prefix [4]byte
 if _,err=io.ReadFull(f,prefix[:]);err!=nil{return fail(err)}
 n:=int(binary.BigEndian.Uint32(prefix[:]))
 if n<1||n>poolMetaLimit||int64(n)+4>=info.Size(){return fail(ErrConflict)}
 header:=make([]byte,n)
 if _,err=io.ReadFull(f,header);err!=nil{return fail(err)}
 if err=strictJSON(header,&r);err!=nil{return fail(err)}
 offset:=int64(n)+4
 if r.descriptor().validate()!=nil||int64(r.PayloadBytes)!=info.Size()-offset||r.SensorID!=s.sensor||r.Stream!=s.stream||r.SchemaVersion!=s.version||batchKey(r.descriptor())!=key{return fail(ErrConflict)}
 return f,r,offset,info,nil
}

// Split requires an actual terminating LF for each record. Unlike ScanLines,
// it never accepts a truncated final line or alters the original bytes.
func releaseLine(data []byte,atEOF bool)(int,[]byte,error){
 if i:=bytes.IndexByte(data,'\n');i>=0{return i+1,data[:i],nil}
 if atEOF&&len(data)>0{return 0,nil,errors.New("sender: incomplete release")}
 return 0,nil,nil
}
// scanReleaseFacts proves the entire byte stream, with bounded per-record
// memory. expectedCount and expectedBytes bound both recovery and handoff.
func scanReleaseFacts(raw io.Reader,compressed io.Writer,expectedCount,expectedBytes int)(count,size int,digest string,err error){
 return scanReleaseProfile(raw,compressed,expectedCount,expectedBytes,nil)
}
func scanReleaseProfile(raw io.Reader,compressed io.Writer,expectedCount,expectedBytes int,validate func([]byte)error)(count,size int,digest string,err error){
 h:=sha256.New()
 var target io.Writer=h
 if compressed!=nil{target=io.MultiWriter(h,compressed)}
 scan:=bufio.NewScanner(io.TeeReader(raw,target))
 scan.Buffer(make([]byte,64<<10),MaxManagedRecordBytes+2)
 scan.Split(releaseLine)
 for scan.Scan(){
  record:=scan.Bytes()
  if len(record)>MaxManagedRecordBytes{return 0,0,"",errors.New("sender: record safety limit exceeded")}
  if validate!=nil{if e:=validate(record);e!=nil{return 0,0,"",e}}else{
   line:=bytes.TrimSpace(record)
   if len(line)==0||line[0]!='{'||!json.Valid(line){return 0,0,"",errors.New("sender: malformed release record")}
  }
  if count>=expectedCount||len(record)+1>expectedBytes-size{return 0,0,"",ErrConflict}
  size+=len(record)+1;count++
 }
 if err:=scan.Err();err!=nil{return 0,0,"",err}
 if count==0||size!=expectedBytes{return 0,0,"",ErrConflict}
 return count,size,hex.EncodeToString(h.Sum(nil)),nil
}
func proveReleaseStream(r Release,raw io.Reader,compressed io.Writer)error{
 var validate func([]byte)error
 if bulk.IsWirelessStream(r.Stream){validate=func(line []byte)error{return validateWirelessReleaseLine(r.Stream,r.SensorID,line)}}
 count,size,digest,err:=scanReleaseProfile(raw,compressed,r.RecordCount,r.PayloadBytes,validate)
 if err!=nil{return err}
 if count!=r.RecordCount||size!=r.PayloadBytes||digest!=r.PayloadSHA256{return ErrConflict}
 return nil
}

func sameImmutableSource(a,b os.FileInfo)bool{
 return a!=nil&&b!=nil&&a.Mode().IsRegular()&&b.Mode().IsRegular()&&os.SameFile(a,b)&&a.Size()==b.Size()&&a.ModTime().Equal(b.ModTime())
}

func truncateScratch(f *os.File,offset int64)error{
 if err:=f.Truncate(offset);err!=nil{return err}
 _,err:=f.Seek(offset,io.SeekStart);return err
}

// cappedCompressed never writes past the admitted scratch capacity. Once
// compression cannot be smaller than the raw member or cannot fit, discard
// further output while finishing the independent input proof. The legacy
// identity fallback remains only for this unchanged wire profile.
type cappedCompressed struct{
 out io.Writer
 n,limit int64
 overflow bool
}
func(w *cappedCompressed) Write(b []byte)(int,error){
 if w.overflow||int64(len(b))>w.limit-w.n{w.overflow=true;return len(b),nil}
 n,err:=w.out.Write(b);w.n+=int64(n)
 if err==nil&&n!=len(b){err=io.ErrShortWrite}
 return n,err
}

// prepareStreamMember proves raw record framing, syntax, count and digest
// while streaming compression straight into bounded scratch. No raw or
// encoded batch-sized byte slice is created. A nonfitting member is rolled
// back before publication; the original release remains available.
func(s *ReleaseSpool) prepareStreamMember(key string,p ContainerPublication,getScratch func()(*os.File,error),start,remaining int64)(out containerSource,exists bool,err error){
 f,r,offset,info,err:=s.openReleaseStream(key);if err!=nil{return out,false,err}
 defer func(){err=errors.Join(err,f.Close())}()
 out=containerSource{key:key,release:r,info:info,offset:start}
 exists,err=p.Existing(r);if err!=nil{return out,false,err}
 raw:=func()io.Reader{return io.NewSectionReader(f,offset,int64(r.PayloadBytes))}
 if exists{
  if err=proveReleaseStream(r,raw(),nil);err!=nil{return out,false,err}
 }else{
  scratch,e:=getScratch();if e!=nil{return out,false,e}
  h:=sha256.New()
  capBytes:=int64(r.PayloadBytes)-1
  if remaining<capBytes{capBytes=remaining}
  if capBytes<0{capBytes=0}
  sink:=&cappedCompressed{out:io.MultiWriter(scratch,h),limit:capBytes}
  gz,e:=gzip.NewWriterLevel(sink,gzip.BestSpeed);if e!=nil{return out,false,e}
  e=proveReleaseStream(r,raw(),gz)
  e=errors.Join(e,gz.Close())
  if e!=nil{return out,false,e}
  d:=r.descriptor()
  if sink.overflow{
   if e=truncateScratch(scratch,start);e!=nil{return out,false,e}
   if int64(r.PayloadBytes)>remaining{return out,false,ErrPoolCapacity}
   // Preserve the pre-existing identity fallback for incompressible
   // members. Recheck the exact copied digest before publication.
   h.Reset()
   n,e:=io.Copy(io.MultiWriter(scratch,h),raw())
   if e!=nil{return out,false,e}
   if n!=int64(r.PayloadBytes)||hex.EncodeToString(h.Sum(nil))!=r.PayloadSHA256{return out,false,ErrConflict}
  }else{
   d.Encoding="gzip";d.EncodedBytes=int(sink.n);d.EncodedSHA256=hex.EncodeToString(h.Sum(nil))
  }
  if e=d.validate();e!=nil{return out,false,e}
  out.descriptor=bulk.Descriptor(d)
 }
 after,e:=f.Stat();if e!=nil{return out,false,e}
 pathInfo,e:=os.Lstat(s.path(key));if e!=nil{return out,false,e}
 if !os.SameFile(info,after)||!os.SameFile(info,pathInfo)||info.Size()!=after.Size()||info.Size()!=pathInfo.Size()||!info.ModTime().Equal(after.ModTime())||!info.ModTime().Equal(pathInfo.ModTime()){return out,false,ErrConflict}
 return out,exists,nil
}
