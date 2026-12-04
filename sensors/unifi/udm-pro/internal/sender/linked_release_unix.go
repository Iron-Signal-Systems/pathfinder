//go:build linux || freebsd || darwin

package sender

import(
 "bytes"
 "encoding/binary"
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
func(w *ActiveWriter) readActiveFacts()(Release,[]byte,error){
 max:=int64(MaxBatchBytes);if w.linkedFormat{max+=linkedPrefixBytes}
 raw,err:=readBounded(w.path,max);if err!=nil{return Release{},nil,err}
 var prefix []byte
 if w.linkedFormat{
  if len(raw)<=linkedPrefixBytes{return Release{},nil,errors.New("sender: incomplete linked active payload")}
  prefix,raw=raw[:linkedPrefixBytes],raw[linkedPrefixBytes:]
 }
 facts,err:=releaseFacts(w.spool.sensor,w.spool.stream,w.spool.version,w.id,raw)
 if err!=nil{return Release{},nil,err}
 // An active2 prefix may be partly written after a crash at sealing. No
 // active2 can have been linked. Recover the payload and rewrite the
 // header. A sealed2 must already have an exact, durable header.
 if w.linkedFormat&&w.sealed{
  expected,err:=linkedHeader(facts)
  if err!=nil||!bytes.Equal(prefix,expected){return Release{},nil,ErrConflict}
 }
 return facts,raw,nil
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
 if r.BatchID!=o.id()||o.Closed==o.Allocated||r.SensorID!=s.sensor||r.Stream!=s.stream||r.SchemaVersion!=s.version{return ErrConflict}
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
