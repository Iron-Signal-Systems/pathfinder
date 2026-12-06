//go:build freebsd || linux

// Package custody writes immutable cold originals. Publication by the writer
// is NOT independent archive verification, B acceptance or retirement authority.
package custody

import (
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "os"
 "os/exec"
 "path/filepath"
 "strings"
 "sync"
 "syscall"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/archivecodec"
)

const (
 DefaultLevel = 8
 ManifestFormat = "pathfinder-cold-original-v1"
 payloadName = "original.ndjson.zst"
 manifestName = "manifest.json"
 maxManifestBytes = 64 << 10
)
var (
 ErrConflict = errors.New("archive: conflicting or corrupt custody")
 ErrCapacity = errors.New("archive: insufficient free space")
)

type Config struct {
 Root string
 ReadyRoot string // required when CompletionRoot is configured
 CompletionRoot string // optional for isolated library tests; required for ArchiveAndPublish
 ZstdPath string
 Level int
 MinFreeBytes uint64
}
type Manifest struct {
 Format string `json:"format"`
 Key string `json:"key"`
 Receipt sensoringest.ReadyReceipt `json:"receipt"`
 ReceiptSHA256 string `json:"receipt_sha256"`
 Codec string `json:"codec"`
 CodecVersion string `json:"codec_version"`
 Level int `json:"level"`
 EncodedBytes int64 `json:"encoded_bytes"`
 EncodedSHA256 string `json:"encoded_sha256"`
}
type Store struct {
 cfg Config
 stage string
 version string
 lock *os.File
 mu sync.Mutex
}

func canonicalDir(path string, perm os.FileMode) error {
 if !filepath.IsAbs(path) || filepath.Clean(path)!=path || path=="/" {return ErrConflict}
 resolved,e:=filepath.EvalSymlinks(path)
 if e!=nil{return e}
 if resolved!=path{return ErrConflict}
 i,e:=os.Lstat(path)
 if e!=nil{return e}
 if !i.IsDir()||i.Mode().Perm()!=perm{return ErrConflict}
 return nil
}
func syncDir(path string)error{
 f,e:=os.Open(path);if e!=nil{return e}
 defer f.Close()
 return f.Sync()
}
func ensureDir(path string,perm os.FileMode)error{
 if e:=os.Mkdir(path,perm);e!=nil{
  if !errors.Is(e,os.ErrExist){return e}
 }else if e=os.Chmod(path,perm);e!=nil{return e}
 if e:=canonicalDir(path,perm);e!=nil{return e}
 return syncDir(filepath.Dir(path))
}
func sameOrNested(a,b string)bool{
 return a==b||strings.HasPrefix(a,b+string(filepath.Separator))||strings.HasPrefix(b,a+string(filepath.Separator))
}
func validKey(key string)bool{
 b,e:=hex.DecodeString(key)
 return e==nil&&len(b)==sha256.Size&&hex.EncodeToString(b)==key
}
func receiptDigest(r sensoringest.ReadyReceipt)(string,error){
 b,e:=json.Marshal(r);if e!=nil{return "",e}
 h:=sha256.Sum256(b)
 return hex.EncodeToString(h[:]),nil
}
func rawProof(r sensoringest.ReadyReceipt)archivecodec.RawProof{
 return archivecodec.RawProof{Bytes:int64(r.PayloadBytes),Records:int64(r.RecordCount),SHA256:r.SHA256}
}
func validateReceipt(key string,r sensoringest.ReadyReceipt)error{
 k,e:=sensoringest.ReadyKey(r.SensorID,r.Stream,r.BatchID)
 if e!=nil||k!=key||r.Format!=sensoringest.ReadyFormat||r.AlreadyPreserved||r.SchemaVersion==""||r.PreservedAt.IsZero()||!validKey(r.SHA256)||r.RecordCount<1||int64(r.RecordCount)>archivecodec.MaxRecords||r.PayloadBytes<r.RecordCount||int64(r.PayloadBytes)>archivecodec.MaxRawBytes{return ErrConflict}
 if r.FirstObservedAt.IsZero()!=r.LastObservedAt.IsZero()||r.LastObservedAt.Before(r.FirstObservedAt){return ErrConflict}
 return nil
}
func (m Manifest) validate(key string)error{
 if m.Format!=ManifestFormat||m.Key!=key||!validKey(key)||m.Codec!="zstd"||m.CodecVersion==""||len(m.CodecVersion)>512||m.Level<archivecodec.MinLevel||m.Level>archivecodec.MaxLevel||m.EncodedBytes<1||m.EncodedBytes>archivecodec.MaxEncodedBytes||!validKey(m.EncodedSHA256){return ErrConflict}
 if e:=validateReceipt(key,m.Receipt);e!=nil{return e}
 h,e:=receiptDigest(m.Receipt);if e!=nil{return e}
 if h!=m.ReceiptSHA256{return ErrConflict}
 return nil
}

// Open requires a pre-provisioned, archive-writer-owned cold dataset root.
// Exclusive flock fences writers and startup staging recovery. No active
// receiver or SoR mount may be nested within this root. Zero Level selects 8;
// capacity reserve is required and provisioned independently of READY.
func Open(cfg Config)(*Store,error){
 if cfg.Level==0{cfg.Level=DefaultLevel}
 if cfg.ZstdPath==""{cfg.ZstdPath="/usr/bin/zstd"}
 if cfg.Level<archivecodec.MinLevel||cfg.Level>archivecodec.MaxLevel||cfg.MinFreeBytes==0||!filepath.IsAbs(cfg.ZstdPath)||filepath.Clean(cfg.ZstdPath)!=cfg.ZstdPath{return nil,errors.New("archive: invalid configuration")}
 if e:=canonicalDir(cfg.Root,0750);e!=nil{return nil,e}
 if cfg.CompletionRoot!=""{
  if e:=canonicalDir(cfg.CompletionRoot,0750);e!=nil{return nil,e}
  if e:=canonicalDir(cfg.ReadyRoot,0750);e!=nil{return nil,e}
  if sameOrNested(cfg.Root,cfg.CompletionRoot)||sameOrNested(cfg.Root,cfg.ReadyRoot)||sameOrNested(cfg.ReadyRoot,cfg.CompletionRoot){return nil,ErrConflict}
 }
 lp:=filepath.Join(cfg.Root,".writer.lock")
 fd,e:=syscall.Open(lp,syscall.O_CREAT|syscall.O_RDWR|syscall.O_NOFOLLOW,0600);if e!=nil{return nil,e}
 lock:=os.NewFile(uintptr(fd),lp)
 success:=false
 defer func(){if !success{lock.Close()}}()
 i,e:=lock.Stat();if e!=nil{return nil,e}
 if !i.Mode().IsRegular()||i.Mode().Perm()!=0600{return nil,ErrConflict}
 if e=syscall.Flock(fd,syscall.LOCK_EX|syscall.LOCK_NB);e!=nil{return nil,fmt.Errorf("archive writer lock: %w",e)}
 ctx,cancel:=context.WithTimeout(context.Background(),10*time.Second);defer cancel()
 cmd:=exec.CommandContext(ctx,cfg.ZstdPath,"--version")
 cmd.Env=[]string{"LC_ALL=C"}
 b,e:=cmd.Output();if e!=nil{return nil,e}
 version:=strings.TrimSpace(string(b))
 if version==""||len(version)>512{return nil,errors.New("archive: invalid codec version")}
 s:=&Store{cfg:cfg,stage:filepath.Join(cfg.Root,".staging"),version:version,lock:lock}
 if e=ensureDir(s.stage,0700);e!=nil{return nil,e}
 if e=s.recoverStaging();e!=nil{return nil,e}
 if cfg.CompletionRoot!=""{
  if e=recoverCompletionTemps(cfg.CompletionRoot);e!=nil{return nil,e}
 }
 success=true
 return s,nil
}
func(s *Store)Close()error{
 s.mu.Lock();defer s.mu.Unlock()
 if s.lock==nil{return nil}
 e:=s.lock.Close();s.lock=nil
 return e
}

// Recover only private, never-published staging directories. Unexpected
// names/types fail closed; historical archives are not scanned or deleted.
func(s *Store)recoverStaging()error{
 f,e:=os.Open(s.stage);if e!=nil{return e};defer f.Close()
 for{
  entries,x:=f.ReadDir(128)
  for _,entry:=range entries{
   if !strings.HasPrefix(entry.Name(),".pending-")||!entry.IsDir(){return ErrConflict}
   path:=filepath.Join(s.stage,entry.Name())
   children,e:=os.ReadDir(path);if e!=nil{return e}
   for _,child:=range children{
    if (child.Name()!=manifestName&&child.Name()!=payloadName)||!child.Type().IsRegular(){return ErrConflict}
   }
   if e=os.RemoveAll(path);e!=nil{return e}
  }
  if errors.Is(x,io.EOF){break};if x!=nil{return x}
 }
 return syncDir(s.stage)
}
func(s *Store)reserve()error{
 var fs syscall.Statfs_t
 if e:=syscall.Statfs(s.cfg.Root,&fs);e!=nil{return e}
 if fs.Bavail<=0||fs.Bsize<=0{return ErrCapacity}
 blocks,size:=uint64(fs.Bavail),uint64(fs.Bsize)
 free:=blocks*size
 if blocks>^uint64(0)/size{free=^uint64(0)}
 // Reserve worst-case codec bound, metadata and configured free-space floor.
 need:=uint64(archivecodec.MaxEncodedBytes)+(1<<20)
 if free<need||free-need<s.cfg.MinFreeBytes{return ErrCapacity}
 return nil
}
func openImmutable(path string,limit int64)(*os.File,error){
 before,e:=os.Lstat(path);if e!=nil{return nil,e}
 if !before.Mode().IsRegular()||before.Mode().Perm()!=0440||before.Size()<1||before.Size()>limit{return nil,ErrConflict}
 fd,e:=syscall.Open(path,syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK,0);if e!=nil{return nil,e}
 f:=os.NewFile(uintptr(fd),path)
 i,e:=f.Stat()
 if e!=nil{f.Close();return nil,e}
 if !os.SameFile(before,i)||i.Size()!=before.Size()||!i.ModTime().Equal(before.ModTime()){f.Close();return nil,ErrConflict}
 return f,nil
}
func readManifest(dir,key string)(Manifest,error){
 var m Manifest
 if e:=canonicalDir(dir,0750);e!=nil{return m,e}
 f,e:=openImmutable(filepath.Join(dir,manifestName),maxManifestBytes);if e!=nil{return m,e};defer f.Close()
 b,e:=io.ReadAll(io.LimitReader(f,maxManifestBytes+1));if e!=nil{return m,e}
 if len(b)>maxManifestBytes{return m,ErrConflict}
 d:=json.NewDecoder(bytes.NewReader(b));d.DisallowUnknownFields()
 if e=d.Decode(&m);e!=nil{return m,e}
 var extra any
 if e=d.Decode(&extra);e!=io.EOF{return m,ErrConflict}
 if e=m.validate(key);e!=nil{return m,e}
 return m,nil
}
func writeManifest(dir string,m Manifest)error{
 if e:=m.validate(m.Key);e!=nil{return e}
 b,e:=json.Marshal(m);if e!=nil{return e}
 if len(b)>maxManifestBytes{return ErrConflict}
 f,e:=os.OpenFile(filepath.Join(dir,manifestName),os.O_CREATE|os.O_EXCL|os.O_WRONLY,0440);if e!=nil{return e}
 defer f.Close()
 if e=f.Chmod(0440);e!=nil{return e}
 if _,e=f.Write(b);e!=nil{return e}
 if e=f.Sync();e!=nil{return e}
 return f.Close()
}
func verifyExisting(ctx context.Context,codec,dir,key,receiptSHA string)(Manifest,error){
 m,e:=readManifest(dir,key);if e!=nil{return m,e}
 if m.ReceiptSHA256!=receiptSHA{return m,ErrConflict}
 f,e:=openImmutable(filepath.Join(dir,payloadName),m.EncodedBytes);if e!=nil{return m,e};defer f.Close()
 if e=archivecodec.Verify(ctx,codec,f,io.Discard,rawProof(m.Receipt),archivecodec.EncodedProof{Bytes:m.EncodedBytes,SHA256:m.EncodedSHA256});e!=nil{return m,fmt.Errorf("%w: %v",ErrConflict,e)}
 return m,nil
}

// Archive copies one exact READY original into cold storage. It never
// mutates READY, and does not require B to have finished. A successful call
// only establishes writer publication, not independent verification.
// Existing immutable objects are checked, never recompressed/replaced when
// an operator changes the compression level.
func(s *Store)Archive(ctx context.Context,ready,key string)(Manifest,error){
 s.mu.Lock();defer s.mu.Unlock()
 return s.archiveLocked(ctx,ready,key)
}

// archiveLocked requires the store mutex and exclusive writer lock.
func(s *Store)archiveLocked(ctx context.Context,ready,key string)(Manifest,error){
 var zero Manifest
 if ctx==nil||!validKey(key){return zero,ErrConflict}
 if s.lock==nil{return zero,errors.New("archive: store closed")}
 if e:=ctx.Err();e!=nil{return zero,e}
 if e:=canonicalDir(ready,0750);e!=nil{return zero,e}
 if sameOrNested(ready,s.cfg.Root)||(s.cfg.CompletionRoot!=""&&(ready!=s.cfg.ReadyRoot||sameOrNested(ready,s.cfg.CompletionRoot))){return zero,ErrConflict}
 r,e:=sensoringest.ReadReadyReceipt(ready,key);if e!=nil{return zero,e}
 if e=validateReceipt(key,r);e!=nil{return zero,e}
 rd,e:=receiptDigest(r);if e!=nil{return zero,e}
 shard:=filepath.Join(s.cfg.Root,key[:2])
 if e=ensureDir(shard,0750);e!=nil{return zero,e}
 final:=filepath.Join(shard,key)
 if _,e=os.Lstat(final);e==nil{
  m,x:=verifyExisting(ctx,s.cfg.ZstdPath,final,key,rd);if x!=nil{return zero,x}
  if x=syncDir(shard);x!=nil{return zero,x}
  if x=syncDir(s.stage);x!=nil{return zero,x}
  return m,nil
 }else if !errors.Is(e,os.ErrNotExist){return zero,e}
 if e=s.reserve();e!=nil{return zero,e}
 src,e:=openImmutable(filepath.Join(ready,key+".ndjson"),int64(r.PayloadBytes));if e!=nil{return zero,e};defer src.Close()
 stage,e:=os.MkdirTemp(s.stage,".pending-");if e!=nil{return zero,e}
 defer os.RemoveAll(stage)
 out,e:=os.OpenFile(filepath.Join(stage,payloadName),os.O_CREATE|os.O_EXCL|os.O_WRONLY,0440);if e!=nil{return zero,e}
 defer out.Close()
 if e=out.Chmod(0440);e!=nil{return zero,e}
 proof,e:=archivecodec.Encode(ctx,s.cfg.ZstdPath,s.cfg.Level,src,out,rawProof(r));if e!=nil{return zero,e}
 if e=out.Sync();e!=nil{return zero,e}
 if e=out.Close();e!=nil{return zero,e}
 m:=Manifest{Format:ManifestFormat,Key:key,Receipt:r,ReceiptSHA256:rd,Codec:"zstd",CodecVersion:s.version,Level:s.cfg.Level,EncodedBytes:proof.Bytes,EncodedSHA256:proof.SHA256}
 if e=writeManifest(stage,m);e!=nil{return zero,e}
 if e=os.Chmod(stage,0750);e!=nil{return zero,e}
 if e=syncDir(stage);e!=nil{return zero,e}
 if e=ctx.Err();e!=nil{return zero,e}
 // Exclusive writer lock and private roots guarantee no competing writer.
 // A nonempty destination directory is never replaced by rename. An
 // unexpected pre-existing object (even empty) must fail closed.
 if _,e=os.Lstat(final);e==nil{return zero,ErrConflict}else if !errors.Is(e,os.ErrNotExist){return zero,e}
 if e=os.Rename(stage,final);e!=nil{return zero,e}
 if e=syncDir(shard);e!=nil{return zero,e}
 if e=syncDir(s.stage);e!=nil{return zero,e}
 return m,nil
}
