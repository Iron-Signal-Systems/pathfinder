//go:build linux || freebsd || darwin

package sender

import (
 "context"
 "encoding/json"
 "errors"
 "io"
 "os"
 "path/filepath"

 "github.com/Iron-Signal-Systems/pathfinder/wire/bulk"
)

// containerSource records the already verified immutable source. The
// lane handoff lock excludes other reclaimers; the release lock covers
// the final identity recheck and grouped unlink.
type containerSource struct {
 key string
 release Release
 info os.FileInfo
 offset int64
 descriptor bulk.Descriptor
}

// ContainerPublication is the transaction boundary supplied by the
// exclusive container pool owner. Existing must prove exact durable
// container membership (or an exact authenticated receipt), not merely
// metadata existence. Publish must durably publish and register the
// container before returning success. A failed callback retires no source.
type ContainerPublication interface {
 Existing(Release)(bool,error)
 Publish(bulk.Manifest,func(bulk.Descriptor)(io.ReadCloser,error))(DurableContainer,error)
}

// HandoffContainer compresses a bounded snapshot of one independent lane
// directly into a durable wire container. There are no .batch artifacts.
// A sequential scratch file is necessary because the canonical wire
// manifest includes the encoded sizes and hashes and precedes the bytes.
// Scratch is never a custody boundary; sources survive until the final
// container is durably published and registered. The caller serializes
// container publication/accounting against its own pool capacity.
func(s *ReleaseSpool) HandoffContainer(ctx context.Context,root string,limit int64,max int,publication ContainerPublication)(int,error){
 return s.handoffContainerSnapshot(ctx,root,limit,max,publication,nil)
}

// A service iteration supplies one ordered immutable release-name snapshot.
// New releases wait for the next iteration; no repeated full directory scans
// between containers. The exclusive handoff lock still protects retirement.
func(s *ReleaseSpool) handoffContainerSnapshot(ctx context.Context,root string,limit int64,max int,publication ContainerPublication,keys []string)(moved int,err error){
 if ctx==nil||publication==nil||max<1||limit<1||limit>bulk.MaxWireBytes||!filepath.IsAbs(root)||filepath.Clean(root)!=root||overlaps(root,s.root){
  return 0,errors.New("sender: invalid container handoff")
 }
 info,err:=os.Lstat(root);if err!=nil{return 0,err}
 if !info.IsDir()||info.Mode().Perm()&0077!=0{return 0,ErrConflict}
 if err=s.budget.checkRoot(root);err!=nil{return 0,err}
 lane,err:=s.lock(".handoff-lock",true);if err!=nil{return 0,err}
 defer lane.Close()
 if keys==nil{
  lock,e:=s.lock(".release-lock",false);if e!=nil{return 0,e}
  keys,_,err=s.keysAndUsed();lock.Close();if err!=nil{return 0,err}
 }
 if len(keys)>max{keys=keys[:max]}
 if len(keys)==0||ctx.Err()!=nil{return 0,nil}
 // Group source retirements. No publication lock is held while reading,
 // compressing, or writing the scratch/container. Only verified source
 // identities can be retired after durable publication.
 var sources []containerSource
 var manifest bulk.Manifest
 var scratch *os.File
 var reserve *VolumeReservation
 defer func(){
  if scratch!=nil{err=errors.Join(err,scratch.Close());err=errors.Join(err,os.Remove(scratch.Name()))}
  if reserve!=nil{err=errors.Join(err,reserve.Release())}
 }()
 empty,e:=json.Marshal(bulk.Manifest{Members:[]bulk.Descriptor{}});if e!=nil{return 0,e}
 wireBytes:=int64(12+len(empty))
 var encodedBytes,rawBytes,records int64
 // Existing exact custody is independently proven by the pool owner.
 // The currently loaded source is still verified before removal.
 for _,key:=range keys{
  if ctx.Err()!=nil{return 0,nil}
  if len(manifest.Members)>=bulk.MaxMembers{break}
  prior,e:=os.Lstat(s.path(key));if e!=nil{return 0,e}
  if !prior.Mode().IsRegular(){return 0,ErrConflict}
  release,raw,e:=s.load(key);if e!=nil{return 0,e}
  after,e:=os.Lstat(s.path(key));if e!=nil{return 0,e}
  if !os.SameFile(prior,after)||prior.Size()!=after.Size()||!prior.ModTime().Equal(after.ModTime()){return 0,ErrConflict}
  source:=containerSource{key:key,release:release,info:after}
  exists,e:=publication.Existing(release);if e!=nil{return 0,e}
  if exists{sources=append(sources,source);continue}
  // s.load has just proven the raw hash, count, and record boundaries.
  // Reuse those facts; compression does not need another raw scan/hash.
  d,encoded,e:=sealVerifiedRelease(release.descriptor(),raw);if e!=nil{return 0,e}
  if !release.matches(d){return 0,ErrConflict}
  bd:=bulk.Descriptor(d)
  metadata,e:=json.Marshal(bd);if e!=nil{return 0,e}
  extra:=int64(len(metadata)+len(encoded))
  if len(manifest.Members)>0{extra++}
  if wireBytes+extra>limit||rawBytes+int64(d.PayloadBytes)>bulk.MaxRawBytes||records+int64(d.RecordCount)>bulk.MaxRecords{
   if len(manifest.Members)==0&&len(sources)==0{return 0,ErrPoolCapacity}
   break
  }
  if scratch==nil{
   // Scratch has a hard bound; the final publication reserves its own
   // exact bytes separately. Both are included in physical admission.
   reserve,e=s.budget.reserve(root,uint64(limit),false);if e!=nil{return 0,e}
   scratch,e=os.CreateTemp(root,".pending-scratch-");if e!=nil{return 0,e}
  }
  n,e:=scratch.Write(encoded);if e!=nil{return 0,e};if n!=len(encoded){return 0,io.ErrShortWrite}
  source.offset=encodedBytes;source.descriptor=bd
  sources=append(sources,source)
  manifest.Members=append(manifest.Members,bd)
  encodedBytes+=int64(n);wireBytes+=extra;rawBytes+=int64(d.PayloadBytes);records+=int64(d.RecordCount)
 }
 if len(sources)==0{return 0,nil}
 if ctx.Err()!=nil{return 0,nil}
 if len(manifest.Members)>0{
  plan,e:=bulk.BuildPlan(manifest,limit);if e!=nil{return 0,e}
  if plan.WireBytes!=wireBytes{return 0,ErrConflict}
  byKey:=make(map[string]containerSource,len(manifest.Members))
  for _,v:=range sources{if v.descriptor.BatchID!=""{byKey[v.key]=v}}
  c,e:=publication.Publish(manifest,func(d bulk.Descriptor)(io.ReadCloser,error){
   if ctx.Err()!=nil{return nil,ctx.Err()}
   v,ok:=byKey[batchKey(Descriptor(d))];if !ok||v.descriptor!=d{return nil,ErrConflict}
   return io.NopCloser(io.NewSectionReader(scratch,v.offset,int64(d.EncodedBytes))),nil
  })
  if e!=nil{return 0,e}
  if c.Plan.ID!=plan.ID||c.Plan.WireBytes!=plan.WireBytes{return 0,ErrConflict}
 }
 // The callback has established durable custody for every new member.
 // Existing members were separately proven. Check the same source
 // inode/size/mtime under the publisher lock before each unlink. A
 // replaced source stays for the next replay, rather than being deleted.
 lock,err:=s.lock(".release-lock",false);if err!=nil{return 0,err}
 defer lock.Close()
 for _,v:=range sources{
  current,e:=os.Lstat(s.path(v.key))
  if e!=nil{return moved,errors.Join(e,(&Pool{root:s.root}).syncDir())}
  if !current.Mode().IsRegular()||!os.SameFile(current,v.info)||current.Size()!=v.info.Size()||!current.ModTime().Equal(v.info.ModTime()){
   return moved,errors.Join(ErrConflict,(&Pool{root:s.root}).syncDir())
  }
  if e=os.Remove(s.path(v.key));e!=nil{return moved,errors.Join(e,(&Pool{root:s.root}).syncDir())}
  moved++
 }
 return moved,(&Pool{root:s.root}).syncDir()
}
