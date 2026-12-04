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
func(w *ActiveWriter) readActiveFacts()(Release,[]byte,error){
 return w.spool.readSourceFacts(w.sourceArtifact())
}
func(s *ReleaseSpool) readSourceFacts(source sourceArtifact)(Release,[]byte,error){
 max:=int64(MaxBatchBytes);if source.linked{max+=linkedPrefixBytes}
 raw,err:=readBounded(source.path,max);if err!=nil{return Release{},nil,err}
 var prefix []byte
 if source.linked{
  if len(raw)<=linkedPrefixBytes{return Release{},nil,errors.New("sender: incomplete linked active payload")}
  prefix,raw=raw[:linkedPrefixBytes],raw[linkedPrefixBytes:]
 }
 facts,err:=releaseFacts(s.sensor,s.stream,s.version,source.id,raw)
 if err!=nil{return Release{},nil,err}
 // Active2 cannot have been published; its header may be repaired.
 // Sealed2 requires exact header equality with the verified payload.
 if source.linked&&source.sealed{
  expected,err:=linkedHeader(facts)
  if err!=nil||!bytes.Equal(prefix,expected){return Release{},nil,ErrConflict}
 }
 return facts,raw,nil
}
// publishSealedSource has no access to live writer state. Its input must
// be exclusively owned, sealed and fsynced. The caller retains the source
// until release publication succeeds and closes the origin only after
// durable unlink. All full source proof remains in this boundary.
func(s *ReleaseSpool) publishSealedSource(source sourceArtifact,managed bool,admission *releaseAdmission)error{
 if !source.sealed||source.id==""{return ErrConflict}
 if source.linked{
  facts,raw,err:=s.readSourceFacts(source);if err!=nil{return err}
  if facts.PayloadBytes!=source.size||facts.RecordCount!=source.count{return ErrConflict}
  return s.publishLinkedRelease(source.path,facts,raw,admission)
 }
 raw,err:=readBounded(source.path,MaxBatchBytes);if err!=nil{return err}
 if len(raw)!=source.size||bytes.Count(raw,[]byte{'\n'})!=source.count{return ErrConflict}
 _,err=s.publishReleaseWithAdmission(source.id,raw,managed,admission)
 return err
}

// publishLinkedRelease accepts a fully verified sealed2 artifact belonging
// to the exclusive active writer. It adds only a directory entry, never
// mutates payload bytes or overwrites a release identity. The caller unlinks
// the source only after this durable publication returns.
func(s *ReleaseSpool) publishLinkedRelease(source string,r Release,raw []byte,admission *releaseAdmission)error{
 if filepath.Ext(source)!=".sealed2"||filepath.Base(source)!=r.BatchID+".sealed2"||len(raw)!=r.PayloadBytes||r.descriptor().validate()!=nil{return ErrConflict}
 lock,err:=s.lock(".release-lock",false);if err!=nil{return err};defer lock.Close()
 o,err:=s.readOrigin();if err!=nil{return err}
 if err=o.verifyRoot(filepath.Dir(source));err!=nil{return err}
 if !o.outstanding(r.BatchID)||r.SensorID!=s.sensor||r.Stream!=s.stream||r.SchemaVersion!=s.version{return ErrConflict}
 key:=batchKey(r.descriptor())
 if prior,b,e:=s.readRelease(key);e==nil{
  if prior!=r||!bytes.Equal(b,raw){return ErrConflict}
  return (&Pool{root:s.root}).syncDir()
 }else if !errors.Is(e,os.ErrNotExist){return e}
 info,err:=os.Lstat(source);if err!=nil{return err}
 need:=int64(linkedPrefixBytes+r.PayloadBytes)
 if !info.Mode().IsRegular()||info.Size()!=need{return ErrConflict}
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
  if err:=os.Link(source,s.path(key));err!=nil{return err}
  return (&Pool{root:s.root}).syncDir()
 })
 if err!=nil{if admission!=nil{admission.valid=false};return err}
 if admission!=nil{admission.upper=used+need}
 return nil
}

// Hash only completely accepted, validated records. The checksum represents
// the exact input accepted by this writer, not whatever happens to be read
// from storage later. Never use it as permission to skip publisher proof.
func(w *ActiveWriter) acceptRecord(record []byte){
 if w.activeDigest!=nil{_,_=w.activeDigest.Write(record)}
 w.size+=len(record);w.count++;w.written++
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
