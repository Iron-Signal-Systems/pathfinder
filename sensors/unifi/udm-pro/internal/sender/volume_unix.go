//go:build linux || freebsd || darwin

package sender

import (
 "encoding/binary"
 "errors"
 "fmt"
 "math"
 "os"
 "path/filepath"
 "strings"
 "syscall"
)

var ErrVolumeCapacity=errors.New("sender: filesystem reserve exhausted")
const volumeOverhead uint64=64<<10

// VolumeBudget coordinates cooperating writers on one filesystem, including
// across producer and sender processes. Active batches reserve once at open,
// not for every observation. Reservations are pessimistic: bytes already
// allocated remain charged until the reservation is released. This is not
// a filesystem quota or a guarantee against unrelated external writers.
type VolumeBudget struct{
 root string
 dev uint64
 minFree,settlementReserve uint64
}
type VolumeReservation struct{
 budget *VolumeBudget
 file *os.File
}
func OpenVolumeBudget(root string,minFree,settlementReserve uint64)(*VolumeBudget,error){
 if !filepath.IsAbs(root)||filepath.Clean(root)!=root||minFree==0||settlementReserve<volumeOverhead||minFree>math.MaxUint64-settlementReserve{
  return nil,errors.New("sender: invalid volume budget")
 }
 if err:=os.MkdirAll(root,0700);err!=nil{return nil,err}
 info,err:=os.Lstat(root);if err!=nil{return nil,err}
 if !info.IsDir()||info.Mode().Perm()&0077!=0{return nil,errors.New("sender: volume budget requires private real directory")}
 real,err:=filepath.EvalSymlinks(root);if err!=nil||real!=root{return nil,errors.New("sender: unsafe volume budget root")}
 st,ok:=info.Sys().(*syscall.Stat_t);if !ok{return nil,errors.New("sender: missing volume identity")}
 b:=&VolumeBudget{root:root,dev:uint64(st.Dev),minFree:minFree,settlementReserve:settlementReserve}
 lock,err:=b.lock();if err!=nil{return nil,err};defer lock.Close()
 binding:=fmt.Sprintf("pathfinder-volume-budget/1\n%d\n%d\n",minFree,settlementReserve)
 path:=filepath.Join(root,".policy")
 prior,err:=readBounded(path,1024)
 if errors.Is(err,os.ErrNotExist){
  if err=(&Pool{root:root}).publish(path,[]byte(binding));err!=nil{return nil,err}
 }else if err!=nil{return nil,err}else if string(prior)!=binding{return nil,errors.New("sender: conflicting volume reserve policy")}
 entries,err:=os.ReadDir(root);if err!=nil{return nil,err}
 for _,e:=range entries{
  if strings.HasPrefix(e.Name(),".pending-"){
   info,err:=e.Info();if err!=nil{return nil,err}
   if !info.Mode().IsRegular(){return nil,errors.New("sender: unsafe volume policy temporary")}
   if err=os.Remove(filepath.Join(root,e.Name()));err!=nil{return nil,err}
  }
 }
 if _,err=b.liveReservations();err!=nil{return nil,err}
 return b,nil
}
func(b *VolumeBudget) lock()(*os.File,error){
 f,err:=os.OpenFile(filepath.Join(b.root,".volume-lock"),os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW,0600)
 if err!=nil{return nil,err}
 info,err:=f.Stat();if err!=nil||!info.Mode().IsRegular(){f.Close();return nil,errors.New("sender: invalid volume lock")}
 if err=syscall.Flock(int(f.Fd()),syscall.LOCK_EX);err!=nil{f.Close();return nil,err}
 return f,nil
}
func(b *VolumeBudget) checkRoot(root string)error{
 if b==nil{return nil}
 real,err:=filepath.EvalSymlinks(root)
 if err!=nil||real!=root||overlaps(root,b.root){return errors.New("sender: unsafe or overlapping volume budget root")}
 info,err:=os.Stat(root);if err!=nil{return err}
 st,ok:=info.Sys().(*syscall.Stat_t)
 if !ok||!info.IsDir()||uint64(st.Dev)!=b.dev{return errors.New("sender: storage root is on a different volume")}
 return nil
}
func(b *VolumeBudget) free() (uint64,error){
 var st syscall.Statfs_t
 if err:=syscall.Statfs(b.root,&st);err!=nil{return 0,err}
 size:=allocationBlockSize(&st)
 if st.Bavail<=0||size==0{return 0,nil}
 blocks:=uint64(st.Bavail)
 if blocks>math.MaxUint64/size{return math.MaxUint64,nil}
 return blocks*size,nil
}
// liveReservations is called only under the common admission lock. A token
// is live precisely while its owner holds an exclusive kernel file lock.
// Process death releases the lock; existing bytes remain counted by statfs.
func(b *VolumeBudget) liveReservations()(uint64,error){
 entries,err:=os.ReadDir(b.root);if err!=nil{return 0,err}
 var total uint64
 for _,e:=range entries{
  name:=e.Name()
  if name==".policy"||name==".volume-lock"{continue}
  if !strings.HasPrefix(name,".reserve-"){return 0,fmt.Errorf("sender: unexpected volume budget entry %q",name)}
  path:=filepath.Join(b.root,name)
  info,err:=os.Lstat(path);if err!=nil{return 0,err}
  if !info.Mode().IsRegular(){return 0,errors.New("sender: unsafe reservation token")}
  f,err:=os.OpenFile(path,os.O_RDWR|syscall.O_NOFOLLOW,0);if err!=nil{return 0,err}
  err=syscall.Flock(int(f.Fd()),syscall.LOCK_EX|syscall.LOCK_NB)
  if err==nil{
   // No cooperating owner is alive. It cannot acquire the admission lock
   // and create a new reservation concurrently with this cleanup.
   err=os.Remove(path);f.Close();if err!=nil{return 0,err};continue
  }
  f.Close()
  if !errors.Is(err,syscall.EWOULDBLOCK)&&!errors.Is(err,syscall.EAGAIN){return 0,err}
  raw,err:=readBounded(path,8);if err!=nil{return 0,err}
  if len(raw)!=8{return 0,errors.New("sender: invalid live reservation")}
  n:=binary.BigEndian.Uint64(raw)
  if n==0||n>math.MaxUint64-total{return 0,errors.New("sender: reservation accounting overflow")}
  total+=n
 }
 return total,nil
}
func(b *VolumeBudget) reserve(root string,bytes uint64,settlement bool)(*VolumeReservation,error){
 if b==nil{return nil,nil}
 if bytes==0||bytes>math.MaxUint64-volumeOverhead{return nil,ErrVolumeCapacity}
 if err:=b.checkRoot(root);err!=nil{return nil,err}
 amount:=bytes+volumeOverhead
 lock,err:=b.lock();if err!=nil{return nil,err};defer lock.Close()
 live,err:=b.liveReservations();if err!=nil{return nil,err}
 free,err:=b.free();if err!=nil{return nil,err}
 floor:=b.minFree
 if !settlement{floor+=b.settlementReserve}
 if free<floor||live>free-floor||amount>free-floor-live{return nil,ErrVolumeCapacity}
 f,err:=os.CreateTemp(b.root,".reserve-");if err!=nil{return nil,err}
 fail:=func(e error)(*VolumeReservation,error){f.Close();os.Remove(f.Name());return nil,e}
 if err=syscall.Flock(int(f.Fd()),syscall.LOCK_EX|syscall.LOCK_NB);err!=nil{return fail(err)}
 var raw [8]byte;binary.BigEndian.PutUint64(raw[:],amount)
 if n,err:=f.Write(raw[:]);err!=nil||n!=len(raw){if err==nil{err=errors.New("sender: short reservation write")};return fail(err)}
 // The token is advisory live-process accounting, not evidence. Kernel
 // locks disappear on reboot, so no persistent reservation is required.
 return &VolumeReservation{budget:b,file:f},nil
}
func(r *VolumeReservation) Release()error{
 if r==nil||r.file==nil{return nil}
 lock,err:=r.budget.lock()
 if err!=nil{closeErr:=r.file.Close();r.file=nil;return errors.Join(err,closeErr)}
 defer lock.Close()
 err=errors.Join(os.Remove(r.file.Name()),r.file.Close());r.file=nil
 return err
}
func(b *VolumeBudget) write(root string,n uint64,settlement bool,fn func()error)error{
 r,err:=b.reserve(root,n,settlement);if err!=nil{return err}
 return errors.Join(fn(),r.Release())
}

// Separate handles may share an authority; two independent authorities on
// one volume are not interchangeable.
func sameBudget(a,b *VolumeBudget)bool{
 if a==nil||b==nil{return a==b}
 return a.root==b.root&&a.dev==b.dev&&a.minFree==b.minFree&&a.settlementReserve==b.settlementReserve
}
