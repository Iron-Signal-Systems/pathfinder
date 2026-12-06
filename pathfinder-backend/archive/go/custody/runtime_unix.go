//go:build freebsd || linux

package custody

import (
 "context"
 "errors"
 "io"
 "os"
 "path/filepath"
 "strings"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
)

// VisitReadyKeys enumerates pending receipts, not cold archive history.
func VisitReadyKeys(ctx context.Context,root string,visit func(string)error)error{
 if ctx==nil||visit==nil{return ErrConflict}
 if e:=canonicalDir(root,0750);e!=nil{return e}
 f,e:=os.Open(root);if e!=nil{return e};defer f.Close()
 for{
  if e=ctx.Err();e!=nil{return e}
  entries,x:=f.ReadDir(128)
  for _,entry:=range entries{
   if e=ctx.Err();e!=nil{return e}
   name:=entry.Name()
   if !strings.HasSuffix(name,".ready.json"){continue}
   key:=strings.TrimSuffix(name,".ready.json")
   if !validKey(key)||!entry.Type().IsRegular(){return ErrConflict}
   if e=visit(key);e!=nil{return e}
  }
  if errors.Is(x,io.EOF){return nil};if x!=nil{return x}
 }
}

// Published validates metadata without repeated payload processing.
func(s *Store)Published(key string)(bool,error){
 if s==nil||!validKey(key){return false,ErrConflict}
 s.mu.Lock();defer s.mu.Unlock()
 if s.lock==nil||s.cfg.CompletionRoot==""{return false,ErrConflict}
 c,e:=ReadCompletion(s.cfg.CompletionRoot,key)
 if errors.Is(e,os.ErrNotExist){return false,nil};if e!=nil{return false,e}
 r,e:=sensoringest.ReadReadyReceipt(s.cfg.ReadyRoot,key);if e!=nil{return false,e}
 rd,e:=receiptDigest(r);if e!=nil{return false,e}
 m,raw,e:=canonicalManifest(filepath.Join(s.cfg.Root,key[:2],key),key);if e!=nil{return false,e}
 if c.ManifestSHA256!=sha(raw)||m.ReceiptSHA256!=rd{return false,ErrConflict}
 if e=syncDir(s.cfg.CompletionRoot);e!=nil{return false,e}
 return true,nil
}

func(v *Verifier)AlreadyVerified(completionRoot,key string)(bool,error){
 if v==nil||!validKey(key){return false,ErrConflict}
 if _,e:=os.Lstat(filepath.Join(v.cfg.ProofRoot,key+ProofSuffix));errors.Is(e,os.ErrNotExist){return false,nil}else if e!=nil{return false,e}
 if _,e:=ReadCatalogBundle(v.cfg.ArchiveRoot,completionRoot,v.cfg.ProofRoot,key);e!=nil{return false,e}
 if e:=syncDir(v.cfg.ProofRoot);e!=nil{return false,e}
 return true,nil
}
