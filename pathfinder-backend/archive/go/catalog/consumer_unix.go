//go:build freebsd || linux

// Package catalog registers independently verified archive metadata. It
// does not own archive files, READY, or receiver retirement authority.
package catalog

import (
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "os"
 "path/filepath"
 "io"
 "bytes"
 "syscall"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/archive/go/custody"
 "github.com/jackc/pgx/v5"
)

const AckSuffix=".catalog-registered.json"
const AckFormat="pathfinder-archive-catalog-registered-v1"

type Config struct {
 ArchiveRoot string
 CompletionRoot string
 ProofRoot string
 AckRoot string
}

type Ack struct {
 Format string `json:"format"`
 Key string `json:"key"`
 ManifestSHA256 string `json:"manifest_sha256"`
 ProofSHA256 string `json:"proof_sha256"`
 MembershipSHA256 string `json:"membership_sha256"`
}

type Consumer struct { cfg Config; db *pgx.Conn }

func digest(s string)string{h:=sha256.Sum256([]byte(s));return hex.EncodeToString(h[:])}
func validKey(key string)bool{b,e:=hex.DecodeString(key);return e==nil&&len(b)==32&&hex.EncodeToString(b)==key}
func validateRoots(cfg Config)error{
 roots:=[]string{cfg.ArchiveRoot,cfg.CompletionRoot,cfg.ProofRoot,cfg.AckRoot}
 infos:=make([]os.FileInfo,0,len(roots))
 for _,root:=range roots{
  if !filepath.IsAbs(root)||filepath.Clean(root)!=root||root=="/"{return custody.ErrConflict}
  resolved,e:=filepath.EvalSymlinks(root);if e!=nil{return e}
  if resolved!=root{return custody.ErrConflict}
  info,e:=os.Lstat(root);if e!=nil{return e}
  if !info.IsDir()||info.Mode().Perm()!=0750{return custody.ErrConflict}
  for i,prior:=range infos{
   a,b:=roots[i],root
   rel,e:=filepath.Rel(a,b);if e!=nil{return e}
   back,e:=filepath.Rel(b,a);if e!=nil{return e}
   outside:=func(p string)bool{return p==".."||len(p)>3&&p[:3]=="../"}
   if os.SameFile(info,prior)||!outside(rel)||!outside(back){return custody.ErrConflict}
  }
  infos=append(infos,info)
 }
 return nil
}

// New binds roots and a dedicated catalog connection. The caller owns
// the connection; serialize calls and never share it with other jobs.
func New(cfg Config,db *pgx.Conn)(*Consumer,error){
 if db==nil{return nil,errors.New("catalog: missing database connection")}
 if e:=validateRoots(cfg);e!=nil{return nil,e}
 return &Consumer{cfg:cfg,db:db},nil
}
func syncDir(root string)error{
 f,e:=os.Open(root);if e!=nil{return e};defer f.Close()
 return f.Sync()
}
func publishAck(root string,a Ack)error{
 if a.Format!=AckFormat||!validKey(a.Key)||!validKey(a.ManifestSHA256)||!validKey(a.ProofSHA256)||!validKey(a.MembershipSHA256){return custody.ErrConflict}
 data,e:=json.Marshal(a);if e!=nil{return e}
 path:=filepath.Join(root,a.Key+AckSuffix)
 f,e:=os.CreateTemp(root,".pending-catalog-");if e!=nil{return e}
 defer os.Remove(f.Name());defer f.Close()
 if e=f.Chmod(0440);e!=nil{return e}
 if _,e=f.Write(data);e!=nil{return e}
 if e=f.Sync();e!=nil{return e}
 if e=f.Close();e!=nil{return e}
 if e=os.Link(f.Name(),path);e!=nil{
  if !errors.Is(e,os.ErrExist){return e}
  fd,x:=syscall.Open(path,syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK,0);if x!=nil{return x}
  prior:=os.NewFile(uintptr(fd),path);defer prior.Close()
  info,x:=prior.Stat();if x!=nil{return x}
  if !info.Mode().IsRegular()||info.Mode().Perm()!=0440||info.Size()!=int64(len(data)){return custody.ErrConflict}
  b,x:=io.ReadAll(io.LimitReader(prior,int64(len(data))+1));if x!=nil{return x}
  if !bytes.Equal(b,data){return custody.ErrConflict}
 }
 return syncDir(root)
}

// Register validates the pinned metadata bundle, then commits the
// complete catalog transaction before publishing its acknowledgement.
// A commit with unknown outcome produces no acknowledgement. Retrying
// the exact registration resolves uncertainty via the SQL replay check.
// An acknowledgment never substitutes for B proof or retirement policy.
func(c *Consumer)Register(ctx context.Context,key string)(Ack,error){
 var zero Ack
 if c==nil||ctx==nil||!validKey(key){return zero,custody.ErrConflict}
 if e:=ctx.Err();e!=nil{return zero,e}
 b,e:=custody.ReadCatalogBundle(c.cfg.ArchiveRoot,c.cfg.CompletionRoot,c.cfg.ProofRoot,key);if e!=nil{return zero,e}
 tx,e:=c.db.Begin(ctx);if e!=nil{return zero,e}
 defer tx.Rollback(context.Background())
 if _,e=tx.Exec(ctx,"SET LOCAL synchronous_commit = on");e!=nil{return zero,e}
 var changed bool
 if e=tx.QueryRow(ctx,"SELECT archive_catalog.register_verified($1::text,$2::text,$3::text,$4::text)",b.ManifestText,b.CompletionText,b.ProofText,b.MembershipText).Scan(&changed);e!=nil{return zero,e}
 if e=tx.Commit(ctx);e!=nil{return zero,fmt.Errorf("catalog commit: %w",e)}
 ack:=Ack{Format:AckFormat,Key:key,ManifestSHA256:digest(b.ManifestText),ProofSHA256:digest(b.ProofText),MembershipSHA256:digest(b.MembershipText)}
 if e=ctx.Err();e!=nil{return zero,e}
 if e=publishAck(c.cfg.AckRoot,ack);e!=nil{return zero,e}
 return ack,nil
}

type PassResult struct { Registered, Waiting, Failed int }

// Pass discovers pending writer events, not cold history. Missing proof
// means waiting; a bad event is reported and does not block other events.
// The outer scanner can fail closed on malformed feed structure.
// No feed cleanup is permitted yet. Repeated passes remain idempotent.
func(c *Consumer)Pass(ctx context.Context,report func(string,error))(PassResult,error){
 var result PassResult
 if c==nil||ctx==nil||report==nil{return result,custody.ErrConflict}
 e:=custody.VisitCompletions(ctx,c.cfg.CompletionRoot,func(event custody.Completion)error{
  if e:=ctx.Err();e!=nil{return e}
  // A writer marker alone is not enough. Check proof presence first.
  if _,e:=os.Lstat(filepath.Join(c.cfg.ProofRoot,event.Key+custody.ProofSuffix));e!=nil{
   if errors.Is(e,os.ErrNotExist){result.Waiting++;return nil}
   result.Failed++;report(event.Key,e);return nil
  }
  if _,e:=c.Register(ctx,event.Key);e!=nil{result.Failed++;report(event.Key,e);return nil}
  result.Registered++
  return nil
 })
 return result,e
}
