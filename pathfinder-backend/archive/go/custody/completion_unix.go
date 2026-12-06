//go:build freebsd || linux

package custody

import (
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "io"
 "os"
 "path/filepath"
 "strings"
)

const (
 CompletionFormat = "pathfinder-cold-writer-completion-v1"
 CompletionSuffix = ".archive-published.json"
 completionTemp = ".pending-completion-"
 maxCompletionBytes = 4096
)

// Completion is a deterministic publication event, not independent
// archive verification, relational acceptance or permission to retire.
type Completion struct {
 Format string `json:"format"`
 Key string `json:"key"`
 ManifestSHA256 string `json:"manifest_sha256"`
}

func (c Completion) valid(key string) bool {
 return c.Format==CompletionFormat&&c.Key==key&&validKey(key)&&validKey(c.ManifestSHA256)
}

// ReadCompletion accepts only exact canonical markers from the separately
// provisioned writer-owned feed. Readers must have a read-only mount.
func ReadCompletion(root,key string)(Completion,error){
 var c Completion
 if !validKey(key){return c,ErrConflict}
 if e:=canonicalDir(root,0750);e!=nil{return c,e}
 return readCompletion(root,key)
}
func readCompletion(root,key string)(Completion,error){
 var c Completion
 f,e:=openImmutable(filepath.Join(root,key+CompletionSuffix),maxCompletionBytes);if e!=nil{return c,e};defer f.Close()
 b,e:=io.ReadAll(io.LimitReader(f,maxCompletionBytes+1));if e!=nil{return c,e}
 if len(b)>maxCompletionBytes{return c,ErrConflict}
 d:=json.NewDecoder(bytes.NewReader(b));d.DisallowUnknownFields()
 if e=d.Decode(&c);e!=nil{return c,e}
 var extra any
 if e=d.Decode(&extra);e!=io.EOF||!c.valid(key){return c,ErrConflict}
 canonical,e:=json.Marshal(c);if e!=nil{return c,e}
 if !bytes.Equal(b,canonical){return c,ErrConflict}
 return c,nil
}

// Startup recovery is restricted to writer-owned private temporary names.
// Never delete published markers; future catalog acknowledgment and READY
// retirement reconciliation must authorize any pending-feed reclamation.
func recoverCompletionTemps(root string)error{
 f,e:=os.Open(root);if e!=nil{return e};defer f.Close()
 for{
  entries,x:=f.ReadDir(128)
  for _,entry:=range entries{
   name:=entry.Name()
   if strings.HasPrefix(name,completionTemp){
    if !entry.Type().IsRegular(){return ErrConflict}
    if e=os.Remove(filepath.Join(root,name));e!=nil{return e}
    continue
   }
   if !strings.HasSuffix(name,CompletionSuffix)||!validKey(strings.TrimSuffix(name,CompletionSuffix))||!entry.Type().IsRegular(){return ErrConflict}
  }
  if errors.Is(x,io.EOF){break};if x!=nil{return x}
 }
 return syncDir(root)
}

func publishCompletion(root string,c Completion)error{
 if !c.valid(c.Key){return ErrConflict}
 b,e:=json.Marshal(c);if e!=nil{return e}
 f,e:=os.CreateTemp(root,completionTemp);if e!=nil{return e}
 defer os.Remove(f.Name());defer f.Close()
 if e=f.Chmod(0440);e!=nil{return e}
 if _,e=f.Write(b);e!=nil{return e}
 if e=f.Sync();e!=nil{return e}
 if e=f.Close();e!=nil{return e}
 path:=filepath.Join(root,c.Key+CompletionSuffix)
 if e=os.Link(f.Name(),path);e!=nil{
  if !errors.Is(e,os.ErrExist){return e}
  prior,x:=readCompletion(root,c.Key);if x!=nil{return x}
  if prior!=c{return ErrConflict}
 }
 // Always repeat the directory barrier on exact replay. No marker is
 // published before the original archive's own durability barriers.
 return syncDir(root)
}

// ArchiveAndPublish is the writer's service-facing transaction boundary.
// If a crash happens after durable cold publication but before the feed
// marker, replay against the still-retained READY original validates the
// existing archive and then publishes the same marker without recompression.
// The writer mutex spans both steps; receiver retirement is not involved.
func(s *Store)ArchiveAndPublish(ctx context.Context,ready,key string)(Manifest,Completion,error){
 var m Manifest
 var c Completion
 if s==nil||ctx==nil||!validKey(key){return m,c,ErrConflict}
 s.mu.Lock();defer s.mu.Unlock()
 if s.cfg.CompletionRoot==""||s.lock==nil{return m,c,ErrConflict}
 if e:=canonicalDir(s.cfg.CompletionRoot,0750);e!=nil{return m,c,e}
 m,e:=s.archiveLocked(ctx,ready,key);if e!=nil{return Manifest{},c,e}
 h,e:=ManifestDigest(m);if e!=nil{return Manifest{},c,e}
 c=Completion{Format:CompletionFormat,Key:key,ManifestSHA256:h}
 if e=ctx.Err();e!=nil{return Manifest{},Completion{},e}
 if e=publishCompletion(s.cfg.CompletionRoot,c);e!=nil{return Manifest{},Completion{},e}
 return m,c,nil
}

// VisitCompletions scans only the pending writer feed, in bounded directory
// chunks. Callbacks receive one validated marker at a time. Discovery is
// not a snapshot; service loops must reconcile missed concurrent entries.
// No wall-clock cursor or archive-tree enumeration is used.
func VisitCompletions(ctx context.Context,root string,visit func(Completion)error)error{
 if ctx==nil||visit==nil{return ErrConflict}
 if e:=canonicalDir(root,0750);e!=nil{return e}
 f,e:=os.Open(root);if e!=nil{return e};defer f.Close()
 for{
  if e=ctx.Err();e!=nil{return e}
  entries,x:=f.ReadDir(128)
  for _,entry:=range entries{
   if e=ctx.Err();e!=nil{return e}
   name:=entry.Name()
   if strings.HasPrefix(name,completionTemp)&&entry.Type().IsRegular(){continue}
   key:=strings.TrimSuffix(name,CompletionSuffix)
   if key==name||!validKey(key)||!entry.Type().IsRegular(){return ErrConflict}
   c,e:=readCompletion(root,key)
   // Writer-owned reclamation may race read-only downstream discovery.
   if errors.Is(e,os.ErrNotExist){continue};if e!=nil{return e}
   if e=visit(c);e!=nil{return e}
  }
  if errors.Is(x,io.EOF){return nil};if x!=nil{return x}
 }
}

// VerifyPublished pins the manifest from the writer's completion root,
// never by hashing a discovered cold object and treating it as authority.
func(v *Verifier)VerifyPublished(ctx context.Context,completionRoot,key string)(Proof,error){
 if v==nil||ctx==nil{return Proof{},ErrConflict}
 for _,root:=range []string{v.cfg.ArchiveRoot,v.cfg.ReadyRoot,v.cfg.ProofRoot}{
  if sameOrNested(completionRoot,root){return Proof{},ErrConflict}
 }
 c,e:=ReadCompletion(completionRoot,key);if e!=nil{return Proof{},e}
 return v.Verify(ctx,c.Key,c.ManifestSHA256)
}
