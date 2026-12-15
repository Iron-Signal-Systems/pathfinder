//go:build linux || freebsd || darwin

package sender

import(
 "bytes"
 "encoding/binary"
 "encoding/hex"
 "encoding/json"
 "errors"
 "os"
 "path/filepath"
 "io"
 "syscall"
)

// The fixed-size JSON header is padded with whitespace, which the existing
// release reader accepts. Active2 and sealed2 are explicit local formats;
// legacy raw active/sealed files and existing release files remain readable.
const linkedHeaderBytes=2048
const linkedPrefixBytes=4+linkedHeaderBytes

func checkLinkVolume(active,release string)error{
 ad,_,err:=originIdentity(active);if err!=nil{return err}
 rd,_,err:=originIdentity(release);if err!=nil{return err}
 if ad!=rd{return errors.New("sender: linked release requires same filesystem")}
 return nil
}
func linkedHeader(r Release)([]byte,error){
 h,err:=json.Marshal(r);if err!=nil{return nil,err}
 if len(h)>linkedHeaderBytes{return nil,errors.New("sender: oversized linked release header")}
 b:=bytes.Repeat([]byte{' '},linkedPrefixBytes)
 binary.BigEndian.PutUint32(b,uint32(linkedHeaderBytes))
 copy(b[4:],h)
 return b,nil
}
// sourceArtifact is an immutable description of one active or sealed
// source. Once sealed, it can be handed to a publisher without accessing
// the live writer's mutable batch fields.
type sourceArtifact struct{
 path,id string
 linked,sealed bool
 size,count int
}
func(w *ActiveWriter) sourceArtifact()sourceArtifact{
 return sourceArtifact{path:w.path,id:w.id,linked:w.linkedFormat,sealed:w.sealed,size:w.size,count:w.count}
}
func(w *ActiveWriter) readActiveFacts()(Release,os.FileInfo,error){
 return w.spool.readSourceFacts(w.sourceArtifact())
}
func(s *ReleaseSpool) readSourceFacts(source sourceArtifact)(Release,os.FileInfo,error){
 f,err:=os.OpenFile(source.path,os.O_RDONLY|syscall.O_NOFOLLOW,0);if err!=nil{return Release{},nil,err}
 defer f.Close()
 info,err:=f.Stat();if err!=nil{return Release{},nil,err}
 offset:=int64(0)
 var prefix []byte
 if source.linked{offset=linkedPrefixBytes}
 maxBytes,maxRecords:=MaxBatchBytes,MaxBatchRecords
 if source.linked{maxBytes,maxRecords=MaxManagedBatchBytes,MaxManagedBatchRecords}
 if !info.Mode().IsRegular()||info.Size()<=offset||info.Size()-offset>int64(maxBytes){return Release{},nil,ErrConflict}
 if source.linked&&source.sealed{
  prefix=make([]byte,linkedPrefixBytes)
  if _,err=io.ReadFull(f,prefix);err!=nil{return Release{},nil,err}
 }
 count,size,hash,err:=scanReleaseFacts(io.NewSectionReader(f,offset,info.Size()-offset),nil,maxRecords,int(info.Size()-offset),wirelessLineValidators(s.sensor,s.stream,s.version)...)
 if err!=nil{return Release{},nil,err}
 facts:=Release{SensorID:s.sensor,Stream:s.stream,SchemaVersion:s.version,BatchID:source.id,PayloadSHA256:hash,PayloadBytes:size,RecordCount:count}
 if err=facts.descriptor().validate();err!=nil{return Release{},nil,err}
 // Only an unpublished active2 header may be repaired during recovery.
 if source.linked&&source.sealed{
  expected,err:=linkedHeader(facts)
  if err!=nil||!bytes.Equal(prefix,expected){return Release{},nil,ErrConflict}
 }
 after,err:=f.Stat();if err!=nil{return Release{},nil,err}
 current,err:=os.Lstat(source.path);if err!=nil{return Release{},nil,err}
 if !sameImmutableSource(info,after)||!sameImmutableSource(info,current){return Release{},nil,ErrConflict}
 return facts,info,nil
}
// publishSealedSource has no access to live writer state. Its input must
// be exclusively owned, sealed and fsynced. The caller retains the source
// until release publication succeeds and closes the origin only after
// durable unlink. Recovery and legacy paths retain full source proof.
func(s *ReleaseSpool) publishSealedSource(source sourceArtifact,managed bool,admission *releaseAdmission)error{
 if !source.sealed||source.id==""{return ErrConflict}
 if source.linked{
  facts,proof,err:=s.readSourceFacts(source);if err!=nil{return err}
  if facts.PayloadBytes!=source.size||facts.RecordCount!=source.count{return ErrConflict}
  return s.publishLinkedRelease(source.path,facts,proof,admission)
 }
 raw,err:=readBounded(source.path,MaxBatchBytes);if err!=nil{return err}
 if len(raw)!=source.size||bytes.Count(raw,[]byte{'\n'})!=source.count{return ErrConflict}
 _,err=s.publishReleaseWithAdmission(source.id,raw,managed,admission)
 return err
}

// publishLiveSeal checks the exact fsynced inode and header against the
// producer's accepted-input digest. No payload scan here: the independent
// sender must prove the complete original before durable container custody.
func(s *ReleaseSpool) publishLiveSeal(source sourceArtifact,r Release,proof os.FileInfo,admission *releaseAdmission)error{
 if !source.sealed||!source.linked||source.id!=r.BatchID||source.size!=r.PayloadBytes||source.count!=r.RecordCount||proof==nil{return ErrConflict}
 f,err:=os.OpenFile(source.path,os.O_RDONLY|syscall.O_NOFOLLOW,0);if err!=nil{return err}
 defer f.Close()
 info,err:=f.Stat();if err!=nil{return err}
 if !sameImmutableSource(proof,info){return ErrConflict}
 expected,err:=linkedHeader(r);if err!=nil{return err}
 header:=make([]byte,linkedPrefixBytes)
 if _,err=io.ReadFull(f,header);err!=nil{return err}
 if !bytes.Equal(expected,header){return ErrConflict}
 after,err:=f.Stat();if err!=nil{return err}
 if !sameImmutableSource(proof,after){return ErrConflict}
 return s.publishLinkedRelease(source.path,r,proof,admission)
}

// publishLinkedRelease accepts a sealed2 artifact belonging
// to the exclusive active writer. It adds only a directory entry, never
// mutates payload bytes or overwrites a release identity. The caller unlinks
// the source only after this durable publication returns.
func(s *ReleaseSpool) publishLinkedRelease(source string,r Release,proof os.FileInfo,admission *releaseAdmission)error{
 if filepath.Ext(source)!=".sealed2"||filepath.Base(source)!=r.BatchID+".sealed2"||proof==nil||r.descriptor().validate()!=nil{return ErrConflict}
 lock,err:=s.lock(".release-lock",false);if err!=nil{return err};defer lock.Close()
 o,err:=s.readOrigin();if err!=nil{return err}
 if err=o.verifyRoot(filepath.Dir(source));err!=nil{return err}
 if !o.outstanding(r.BatchID)||r.SensorID!=s.sensor||r.Stream!=s.stream||r.SchemaVersion!=s.version{return ErrConflict}
 key:=batchKey(r.descriptor())
 info,err:=os.Lstat(source);if err!=nil{return err}
 need:=int64(linkedPrefixBytes)+int64(r.PayloadBytes)
 if !sameImmutableSource(proof,info)||info.Size()!=need{return ErrConflict}
 if f,prior,offset,existing,e:=s.openReleaseStream(key);e==nil{
  defer f.Close()
  if prior!=r{return ErrConflict}
  // Ordinary crash replay is the same inode. A separately published
  // exact copy must still prove byte equality, without buffering a batch.
  if !os.SameFile(info,existing){
   src,e:=os.OpenFile(source,os.O_RDONLY|syscall.O_NOFOLLOW,0);if e!=nil{return e}
   defer src.Close()
   opened,e:=src.Stat();if e!=nil{return e}
   if !sameImmutableSource(info,opened){return ErrConflict}
   if e=compareReleasePayloads(io.NewSectionReader(src,linkedPrefixBytes,int64(r.PayloadBytes)),io.NewSectionReader(f,offset,int64(r.PayloadBytes)),int64(r.PayloadBytes));e!=nil{return e}
   end,e:=src.Stat();if e!=nil{return e}
   if !sameImmutableSource(info,end){return ErrConflict}
  }else if !sameImmutableSource(info,existing){return ErrConflict}
  end,e:=f.Stat();if e!=nil{return e}
  current,e:=os.Lstat(s.path(key));if e!=nil{return e}
  currentSource,e:=os.Lstat(source);if e!=nil{return e}
  if !sameImmutableSource(existing,end)||!sameImmutableSource(existing,current)||!sameImmutableSource(info,currentSource){return ErrConflict}
  return (&Pool{root:s.root}).syncDir()
 }else if !errors.Is(e,os.ErrNotExist){return e}
 var used int64
 if admission!=nil&&admission.valid&&admission.upper<=s.limit&&need<=s.limit-admission.upper{
  used=admission.upper
 }else{
  _,used,err=s.scanReleases(false)
  if err!=nil{if admission!=nil{admission.valid=false};return err}
  if admission!=nil{admission.upper=used;admission.valid=true}
 }
 if used>s.limit||need>s.limit-used{return ErrSpoolCapacity}
 // The source blocks are already allocated. Reserve only metadata
 // overhead, not a second payload. The source file was fsynced at seal.
 err=s.budget.write(s.root,1,false,func()error{
  current,e:=os.Lstat(source);if e!=nil{return e};if !sameImmutableSource(info,current){return ErrConflict}
  if err:=os.Link(source,s.path(key));err!=nil{return err}
  return (&Pool{root:s.root}).syncDir()
 })
 if err!=nil{if admission!=nil{admission.valid=false};return err}
 if admission!=nil{admission.upper=used+need}
 return nil
}

// Hash only completely accepted, validated records. The checksum represents
// the exact input accepted by this writer, not whatever happens to be read
// from storage later. The independent sender proves the stored payload
// before compressed custody; recovered sources still require full proof.
func(w *ActiveWriter) acceptRecord(record []byte){w.acceptRecords(record,1)}
func(w *ActiveWriter) acceptRecords(data []byte,count int){
 if w.activeDigest!=nil{_,_=w.activeDigest.Write(data)}
 w.size+=len(data);w.count+=count;w.written+=uint64(count)
}
func(w *ActiveWriter) sealFacts()(Release,error){
 if w.activeDigest==nil{
  // Recovered sources have no trusted in-process input digest. Preserve
  // full recovery parsing and hashing, never reconstruct a live checksum
  // from an unverified header.
  facts,_,err:=w.readActiveFacts();if err!=nil{return Release{},err}
  if facts.PayloadBytes!=w.size||facts.RecordCount!=w.count{return Release{},ErrConflict}
  return facts,nil
 }
 info,err:=w.file.Stat();if err!=nil{return Release{},err}
 if !info.Mode().IsRegular()||info.Size()!=int64(linkedPrefixBytes+w.size){return Release{},ErrConflict}
 facts:=Release{SensorID:w.spool.sensor,Stream:w.spool.stream,SchemaVersion:w.spool.version,BatchID:w.id,
  PayloadSHA256:hex.EncodeToString(w.activeDigest.Sum(nil)),PayloadBytes:w.size,RecordCount:w.count}
 if err=facts.descriptor().validate();err!=nil{return Release{},err}
 return facts,nil
}

// Compare independent replay files in fixed chunks. Exact equality remains
// stronger than merely accepting equal metadata or claimed digests.
func compareReleasePayloads(a,b io.Reader,size int64)error{
 var x,y [64<<10]byte
 for size>0{
  n:=int64(len(x));if size<n{n=size}
  if _,err:=io.ReadFull(a,x[:int(n)]);err!=nil{return err}
  if _,err:=io.ReadFull(b,y[:int(n)]);err!=nil{return err}
  if !bytes.Equal(x[:int(n)],y[:int(n)]){return ErrConflict}
  size-=n
 }
 return nil
}
