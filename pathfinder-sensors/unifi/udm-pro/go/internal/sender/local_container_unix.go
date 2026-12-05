//go:build linux || freebsd || darwin

package sender

import(
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/binary"
 "encoding/hex"
 "errors"
 "io"
 "os"
 "path/filepath"
 "strings"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
)

// Local-only layout: encoded member bytes | canonical wire header |
// footer. The network still receives the original manifest-first stream.
// No sparse padding, duplicate payload, sidecar, or new wire protocol.
const localFooterBytes=16
var localFooterMagic=[8]byte{'P','F','L','O','C','A','L',1}

func readStoredContainer(f *os.File,size,limit int64)(bulk.Plan,[]byte,int64,error){
 if size<12||size>limit+localFooterBytes{return bulk.Plan{},nil,0,ErrConflict}
 if _,err:=f.Seek(0,io.SeekStart);err!=nil{return bulk.Plan{},nil,0,err}
 if p,err:=bulk.ReadManifest(f,limit);err==nil&&p.WireBytes==size{return p,nil,0,nil}
 if size<localFooterBytes+12{return bulk.Plan{},nil,0,ErrConflict}
 var footer [localFooterBytes]byte
 if _,err:=f.ReadAt(footer[:],size-localFooterBytes);err!=nil{return bulk.Plan{},nil,0,err}
 if !bytes.Equal(footer[:8],localFooterMagic[:]){return bulk.Plan{},nil,0,ErrConflict}
 n:=binary.BigEndian.Uint64(footer[8:])
 if n<12||n>bulk.MaxManifestBytes+12||n>uint64(size-localFooterBytes){return bulk.Plan{},nil,0,ErrConflict}
 payload:=size-localFooterBytes-int64(n)
 header:=make([]byte,int(n))
 if _,err:=f.ReadAt(header,payload);err!=nil{return bulk.Plan{},nil,0,err}
 r:=bytes.NewReader(header)
 p,err:=bulk.ReadManifest(r,limit);if err!=nil{return bulk.Plan{},nil,0,err}
 if r.Len()!=0||p.WireBytes!=size-localFooterBytes{return bulk.Plan{},nil,0,ErrConflict}
 var encoded int64
 for _,d:=range p.Manifest.Members{encoded+=int64(d.EncodedBytes)}
 if encoded!=payload{return bulk.Plan{},nil,0,ErrConflict}
 return p,header,payload,nil
}

// ReaderAt presents the canonical network byte offsets, including for
// exact member replay checks. SectionReader supplies sequential Read/Seek.
type localWireView struct{f *os.File;header []byte;payload int64}
func(v *localWireView) ReadAt(b []byte,off int64)(int,error){
 if off<0{return 0,ErrConflict}
 if len(b)==0{return 0,nil}
 h:=int64(len(v.header))
 if off>=h+v.payload{return 0,io.EOF}
 n:=0
 if off<h{
  n=copy(b,v.header[off:]);off+=int64(n);b=b[n:]
 }
 if len(b)==0{return n,nil}
 remaining:=v.payload-(off-h)
 if remaining<=0{return n,io.EOF}
 want:=len(b)
 if int64(want)>remaining{want=int(remaining)}
 k,err:=v.f.ReadAt(b[:want],off-h);n+=k
 if err!=nil{return n,err}
 if k!=len(b){return n,io.EOF}
 return n,nil
}
type localWireReader struct{*io.SectionReader;f *os.File}
func(r *localWireReader) Close()error{return r.f.Close()}

// The handoff's private temporary file holds the sole compressed payload
// copy. Verify each encoded digest before append, fsync and atomic link.
// The caller retains the temporary path and all raw releases until success.
func publishPreparedContainer(ctx context.Context,root string,limit int64,plan bulk.Plan,f *os.File)(DurableContainer,error){
 if ctx==nil||f==nil||filepath.Dir(f.Name())!=root||!strings.HasPrefix(filepath.Base(f.Name()),".pending-scratch-"){return DurableContainer{},ErrConflict}
 if err:=ctx.Err();err!=nil{return DurableContainer{},err}
 check,err:=bulk.BuildPlan(plan.Manifest,limit);if err!=nil||check.ID!=plan.ID||check.WireBytes!=plan.WireBytes{return DurableContainer{},ErrConflict}
 info,err:=f.Stat();if err!=nil{return DurableContainer{},err}
 current,err:=os.Lstat(f.Name());if err!=nil{return DurableContainer{},err}
 if !sameImmutableSource(info,current)||info.Mode().Perm()&0077!=0{return DurableContainer{},ErrConflict}
 var offset int64
 for _,d:=range plan.Manifest.Members{
  if err=ctx.Err();err!=nil{return DurableContainer{},err}
  h:=sha256.New()
  n,e:=io.Copy(h,io.NewSectionReader(f,offset,int64(d.EncodedBytes)))
  if e!=nil{return DurableContainer{},e}
  if n!=int64(d.EncodedBytes)||hex.EncodeToString(h.Sum(nil))!=d.EncodedSHA256{return DurableContainer{},ErrConflict}
  offset+=n
 }
 after,err:=f.Stat();if err!=nil{return DurableContainer{},err}
 if !sameImmutableSource(info,after)||info.Size()!=offset{return DurableContainer{},ErrConflict}
 if _,err=f.Seek(offset,io.SeekStart);err!=nil{return DurableContainer{},err}
 p,err:=bulk.WriteHeader(f,plan.Manifest,limit);if err!=nil{return DurableContainer{},err}
 if p.ID!=plan.ID{return DurableContainer{},ErrConflict}
 var footer [localFooterBytes]byte
 copy(footer[:8],localFooterMagic[:]);binary.BigEndian.PutUint64(footer[8:],uint64(plan.WireBytes-offset))
 n,err:=f.Write(footer[:]);if err!=nil{return DurableContainer{},err};if n!=len(footer){return DurableContainer{},io.ErrShortWrite}
 if err=ctx.Err();err!=nil{return DurableContainer{},err}
 if err=f.Sync();err!=nil{return DurableContainer{},err}
 dest:=filepath.Join(root,plan.ID+".bulk")
 // The indexed pool rejects previously registered identities; a conflicting
 // path is never overwritten. Recovery reconciles a post-link failure.
 if _,err=os.Lstat(dest);!errors.Is(err,os.ErrNotExist){return DurableContainer{},ErrConflict}
 if err=os.Link(f.Name(),dest);err!=nil{return DurableContainer{},err}
 if err=(&Pool{root:root}).syncDir();err!=nil{return DurableContainer{},err}
 return OpenDurableContainer(dest,limit)
}
