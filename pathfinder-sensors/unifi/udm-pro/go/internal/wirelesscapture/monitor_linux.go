//go:build linux
package wirelesscapture

import(
 "context"
 "encoding/binary"
 "errors"
 "fmt"
 "syscall"
 "time"
 "unsafe"
)
const(
 afBluetooth=31
 hciChannelMonitor=2
 hciDeviceNone=0xffff
 monitorEventPacket=3
)
type monitorAddress struct{Family,Device,Channel uint16}
type MonitorStats struct{Packets,Ignored,Malformed,Unsupported,LE,Classic uint64}
// ObserveHCI only opens the kernel monitor channel. It never writes to
// the socket, changes controller configuration, enables discovery, pairs
// devices, or alters Wi-Fi interfaces. Scope is bound to one explicit
// controller index; reports from other controllers are ignored.
func ObserveHCI(ctx context.Context,index uint16,s Scope,emit func(Reports)error)(MonitorStats,error){
 return ObserveHCIReady(ctx,index,s,func(){},emit,func()error{return nil})
}
// ObserveHCIReady signals after successful monitor bind, before any report
// is read. Tick is called on the same owner as emit, including idle timeouts.
func ObserveHCIReady(ctx context.Context,index uint16,s Scope,ready func(),emit func(Reports)error,tick func()error)(MonitorStats,error){
 var stats MonitorStats
 if ready==nil||tick==nil{return stats,errors.New("missing HCI monitor callbacks")}
 if ctx==nil||emit==nil||index==hciDeviceNone||s.Interface!=fmt.Sprintf("hci%d",index)||s.Sensor==""||s.Instance==""||s.WindowSeconds<1||s.WindowSeconds>3600||3600%s.WindowSeconds!=0{return stats,errors.New("invalid HCI monitor configuration")}
 fd,e:=syscall.Socket(afBluetooth,syscall.SOCK_RAW|syscall.SOCK_CLOEXEC,1);if e!=nil{return stats,e};defer syscall.Close(fd)
 addr:=monitorAddress{afBluetooth,hciDeviceNone,hciChannelMonitor}
 _,_,errno:=syscall.Syscall(syscall.SYS_BIND,uintptr(fd),uintptr(unsafe.Pointer(&addr)),unsafe.Sizeof(addr));if errno!=0{return stats,errno}
 timeout:=syscall.NsecToTimeval((250*time.Millisecond).Nanoseconds())
 if e=syscall.SetsockoptTimeval(fd,syscall.SOL_SOCKET,syscall.SO_RCVTIMEO,&timeout);e!=nil{return stats,e}
 // HCI events fit into 257 bytes; larger monitor packets may represent
 // unrelated ACL traffic, which is never decoded or persisted.
 buf:=make([]byte,4096)
 ready()
 for ctx.Err()==nil{
  if e=tick();e!=nil{return stats,e}
  n,_,flags,_,e:=syscall.Recvmsg(fd,buf,nil,0)
  if e==syscall.EAGAIN||e==syscall.EWOULDBLOCK||e==syscall.EINTR{continue}
  if e!=nil{return stats,e};stats.Packets++
  now:=time.Now().UnixNano()
  if n<6{stats.Malformed++;continue}
  p:=buf[:n]
  if binary.LittleEndian.Uint16(p[:2])!=monitorEventPacket||binary.LittleEndian.Uint16(p[2:4])!=index{stats.Ignored++;continue}
  if flags&syscall.MSG_TRUNC!=0||int(binary.LittleEndian.Uint16(p[4:6]))!=n-6{stats.Malformed++;continue}
  got,e:=DecodeHCI(s,now,p[6:]);if e!=nil{stats.Malformed++;continue}
  if got.Unsupported{stats.Unsupported++;continue}
  if e=emit(got);e!=nil{return stats,e}
  stats.LE+=uint64(len(got.LE));stats.Classic+=uint64(len(got.Classic))
 }
 return stats,nil
}
