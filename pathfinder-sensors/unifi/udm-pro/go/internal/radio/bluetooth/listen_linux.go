//go:build linux && (arm64 || amd64)

package bluetooth

import (
 "context"
 "errors"
 "fmt"
 "runtime"
 "syscall"
 "time"
 "unsafe"
)

type Stats struct {
 Datagrams uint64 `json:"datagrams"`
 Unrelated uint64 `json:"unrelated"`
 OtherController uint64 `json:"other_controller"`
 Malformed uint64 `json:"malformed"`
 Truncated uint64 `json:"truncated"`
 Delivered uint64 `json:"delivered"`
}

type sockaddrHCI struct {Family,Device,Channel uint16}

// Listen opens a read-only-in-use management socket. It never sends a
// management command, changes radio state, or starts/stops discovery.
// A separate authorized BlueZ discovery session supplies discovery events.
// Socket errors are returned; statistics are not RF loss measurements.
func Listen(ctx context.Context,controller uint16,emit func(Discovery)error)(Stats,error){
 return ListenReady(ctx,controller,nil,emit)
}

// ListenReady signals readiness only after the socket is configured.
func ListenReady(ctx context.Context,controller uint16,ready func(),emit func(Discovery)error)(s Stats,err error){
 if emit==nil{return s,errors.New("missing discovery sink")}
 fd,err:=syscall.Socket(31,syscall.SOCK_RAW|syscall.SOCK_CLOEXEC,1)
 if err!=nil{return s,fmt.Errorf("Bluetooth management socket: %w",err)}
 defer syscall.Close(fd)
 sa:=sockaddrHCI{Family:31,Device:0xffff,Channel:3}
 _,_,errno:=syscall.Syscall(syscall.SYS_BIND,uintptr(fd),uintptr(unsafe.Pointer(&sa)),unsafe.Sizeof(sa))
 runtime.KeepAlive(&sa)
 if errno!=0{return s,fmt.Errorf("Bluetooth management bind: %w",errno)}
 tv:=syscall.NsecToTimeval(int64(250*time.Millisecond))
 if err=syscall.SetsockoptTimeval(fd,syscall.SOL_SOCKET,syscall.SO_RCVTIMEO,&tv);err!=nil{return s,err}
 buf:=make([]byte,MaxDatagram)
 if ready!=nil{ready()}
 for {
  if ctx.Err()!=nil{return s,nil}
  // No source sockaddr: Go syscall does not decode sockaddr_hci.
  // MSG_TRUNC returns the full datagram length on supported sockets.
  nr,_,receiveErrno:=syscall.Syscall6(syscall.SYS_RECVFROM,uintptr(fd),uintptr(unsafe.Pointer(&buf[0])),uintptr(len(buf)),syscall.MSG_TRUNC,0,0)
  runtime.KeepAlive(buf)
  n:=int(nr)
  at:=time.Now()
  if receiveErrno==syscall.EAGAIN||receiveErrno==syscall.EINTR{continue}
  if receiveErrno!=0{return s,fmt.Errorf("Bluetooth management receive: %w",receiveErrno)}
  s.Datagrams++
  if n>len(buf){s.Truncated++;continue}
  d,e:=Decode(buf[:n],at)
  if e!=nil{s.Malformed++;continue}
  if d==nil{s.Unrelated++;continue}
  if d.Controller!=controller{s.OtherController++;continue}
  if e=emit(*d);e!=nil{return s,e}
  s.Delivered++
 }
}
