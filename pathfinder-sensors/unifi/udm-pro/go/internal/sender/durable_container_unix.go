//go:build linux || freebsd || darwin

package sender

import (
 "errors"
 "io"
 "os"
 "path/filepath"
 "syscall"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
)

// DurableContainer is an immutable exact wire-format file. Publication
// never retires sources or acknowledges receiver custody.
type DurableContainer struct {
 Path string
 Plan bulk.Plan
 StagedAt time.Time
 // StoredBytes includes local framing overhead, not just transmitted bytes.
 StoredBytes int64
}

// OpenDurableContainer reads only the manifest and stat metadata.
func OpenDurableContainer(path string, limit int64)(DurableContainer,error){
 var zero DurableContainer
 f,err:=os.OpenFile(path,os.O_RDONLY|syscall.O_NOFOLLOW,0);if err!=nil{return zero,err}
 defer f.Close()
 info,err:=f.Stat();if err!=nil{return zero,err}
 if !info.Mode().IsRegular()||info.Size()<1||info.Mode().Perm()&0077!=0{return zero,ErrConflict}
 p,_,_,err:=readStoredContainer(f,info.Size(),limit);if err!=nil{return zero,err}
 if filepath.Base(path)!=p.ID+".bulk"{return zero,ErrConflict}
 return DurableContainer{Path:path,Plan:p,StagedAt:info.ModTime().UTC(),StoredBytes:info.Size()},nil
}

// PublishDurableContainer checks encoded hashes while writing, then syncs
// file and directory before returning. Caller retains sources until success.
func PublishDurableContainer(root string,limit int64,budget *VolumeBudget,m bulk.Manifest,open func(bulk.Descriptor)(io.ReadCloser,error))(out DurableContainer,err error){
 if !filepath.IsAbs(root)||filepath.Clean(root)!=root||open==nil{return out,ErrConflict}
 info,err:=os.Lstat(root);if err!=nil{return out,err}
 if !info.IsDir()||info.Mode().Perm()&0077!=0{return out,ErrConflict}
 if err=budget.checkRoot(root);err!=nil{return out,err}
 p,err:=bulk.BuildPlan(m,limit);if err!=nil{return out,err}
 dest:=filepath.Join(root,p.ID+".bulk")
 if prior,e:=OpenDurableContainer(dest,limit);e==nil{
  f,e:=prior.Open();if e!=nil{return out,e}
  check,e:=bulk.ReadManifest(f,limit)
  if e==nil{e=bulk.ReadMemberStreams(f,check,bulk.VerifyEncodedStream)}
  e=errors.Join(e,f.Close())
  if e!=nil{return out,e}
  if prior.Plan.ID!=p.ID||prior.Plan.WireBytes!=p.WireBytes{return out,ErrConflict}
  if e=(&Pool{root:root}).syncDir();e!=nil{return out,e}
  return prior,nil
 }else if !errors.Is(e,os.ErrNotExist){return out,e}
 reservation,err:=budget.reserve(root,uint64(p.WireBytes),false);if err!=nil{return out,err}
 defer func(){if reservation!=nil{err=errors.Join(err,reservation.Release())}}()
 f,err:=os.CreateTemp(root,".pending-bulk-");if err!=nil{return out,err}
 defer os.Remove(f.Name())
 actual,e:=bulk.Write(f,p.Manifest,limit,open)
 if e==nil&&(actual.ID!=p.ID||actual.WireBytes!=p.WireBytes){e=ErrConflict}
 if e==nil{e=f.Sync()}
 if e=errors.Join(e,f.Close());e!=nil{return out,e}
 if err=os.Link(f.Name(),dest);err!=nil{return out,err}
 if err=(&Pool{root:root}).syncDir();err!=nil{return out,err}
 if err=os.Remove(f.Name());err!=nil{return out,err}
 if err=(&Pool{root:root}).syncDir();err!=nil{return out,err}
 return OpenDurableContainer(dest,limit)
}

// Open returns one sequential reader of the already framed body. Recheck
// manifest and size on the same descriptor, then rewind. No per-member opens.
func(c DurableContainer) Open()(io.ReadCloser,error){
 f,err:=os.OpenFile(c.Path,os.O_RDONLY|syscall.O_NOFOLLOW,0);if err!=nil{return nil,err}
 fail:=func(e error)(io.ReadCloser,error){_ = f.Close();return nil,e}
 info,err:=f.Stat();if err!=nil{return fail(err)}
 if !info.Mode().IsRegular()||info.Mode().Perm()&0077!=0{return fail(ErrConflict)}
 if c.StoredBytes!=0&&info.Size()!=c.StoredBytes{return fail(ErrConflict)}
 p,header,payload,err:=readStoredContainer(f,info.Size(),bulk.MaxWireBytes);if err!=nil{return fail(err)}
 if p.ID!=c.Plan.ID||p.WireBytes!=c.Plan.WireBytes||filepath.Base(c.Path)!=p.ID+".bulk"{return fail(ErrConflict)}
 if header==nil{
  if _,err=f.Seek(0,io.SeekStart);err!=nil{return fail(err)}
  return f,nil
 }
 view:=&localWireView{f:f,header:header,payload:payload}
 return &localWireReader{SectionReader:io.NewSectionReader(view,0,p.WireBytes),f:f},nil
}
