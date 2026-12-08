//go:build linux

package sender

import (
 "context"
 "errors"
 "fmt"
 "net"
 "net/netip"
 "sync"
 "syscall"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/capture"
)

// UploadRegistration must acknowledge an exact tuple before returning.
// Release removes only this registration, not an endpoint-wide rule.
type UploadRegistration interface {
 Release() error
}
type RegisterUpload func(context.Context,capture.UploadTuple)(UploadRegistration,error)

type registeredUploadConn struct{
 net.Conn
 lease UploadRegistration
 once sync.Once
 closeErr error
}
// Local leases signal collector disconnect. Close the actual network
// connection immediately, without waiting on a release round trip.
func(c *registeredUploadConn)watchLease(){
 if lease,ok:=c.lease.(interface{Done()<-chan struct{}});ok{
  go func(){<-lease.Done();_ = c.Conn.Close()}()
 }
}
func(c *registeredUploadConn)Close()error{
 c.once.Do(func(){
  // Remove the matcher before freeing the socket's reserved port.
  // Late TCP teardown packets remain evidence rather than risking stale exclusion.
  c.closeErr=errors.Join(c.lease.Release(),c.Conn.Close())
 })
 return c.closeErr
}

// dialRegisteredUpload is an opt-in numeric TCP connection primitive.
// Its caller must resolve the receiver using the existing bound resolver
// and select a verified local address. It is not yet wired into delivery.
// DNS and unrelated connections never call this primitive.
func dialRegisteredUpload(ctx context.Context,iface string,local netip.Addr,remote netip.AddrPort,register RegisterUpload)(net.Conn,error){
 if ctx==nil||register==nil||!egressInterfaceName.MatchString(iface)||iface=="."||iface==".."||
 !local.IsGlobalUnicast()||!remote.Addr().IsGlobalUnicast()||local.Is4In6()||remote.Addr().Is4In6()||
 local.Zone()!=""||remote.Addr().Zone()!=""||local.BitLen()!=remote.Addr().BitLen()||local==remote.Addr()||remote.Port()==0{
  return nil,errors.New("sender: invalid registered upload endpoints")
 }
 if err:=ctx.Err();err!=nil{return nil,err}
 link,err:=net.InterfaceByName(iface)
 if err!=nil{return nil,err}
 if link.Flags&net.FlagUp==0||len(link.HardwareAddr)!=6{return nil,errors.New("sender: upload interface unavailable")}
 addrs,err:=link.Addrs();if err!=nil{return nil,err}
 found:=false
 for _,a:=range addrs{
  p,e:=netip.ParsePrefix(a.String());if e==nil&&p.Addr()==local{found=true;break}
 }
 if !found{return nil,errors.New("sender: local address not assigned to upload interface")}
 var lease UploadRegistration
 var expected netip.AddrPort
 network:="tcp6"
 if local.Is4(){network="tcp4"}
 // A numeric address and explicit family ensure only one connection attempt.
 // ControlContext runs after socket creation but before connect(2).
 d:=net.Dialer{ControlContext:func(controlCtx context.Context,n,address string,raw syscall.RawConn)error{
  if n!=network||address!=remote.String()||lease!=nil{return errors.New("sender: unexpected upload socket")}
  current,e:=net.InterfaceByName(iface)
  if e!=nil{return e}
  if current.Index!=link.Index||current.HardwareAddr.String()!=link.HardwareAddr.String()||current.Flags&net.FlagUp==0{return errors.New("sender: upload interface identity changed")}
  var bindErr error
  if e=raw.Control(func(fd uintptr){
   socket:=int(fd)
   if bindErr=syscall.SetsockoptString(socket,syscall.SOL_SOCKET,syscall.SO_BINDTODEVICE,iface);bindErr!=nil{return}
   expected,bindErr=reserveUploadPort(socket,local)
  });e!=nil{return e}
  if bindErr!=nil{return bindErr}
  tuple:=capture.UploadTuple{Interface:iface,InterfaceIndex:link.Index,LocalMAC:link.HardwareAddr.String(),Local:expected,Remote:remote}
  if _,e=capture.CompileUploadTuples([]capture.UploadTuple{tuple});e!=nil{return e}
  lease,e=register(controlCtx,tuple)
  if e!=nil{return e}
  if lease==nil{return errors.New("sender: registration returned no lease")}
  return controlCtx.Err()
 }}
 conn,err:=d.DialContext(ctx,network,remote.String())
 if err!=nil{
  if lease!=nil{err=errors.Join(err,lease.Release())}
  return nil,err
 }
 actual,ok:=conn.LocalAddr().(*net.TCPAddr)
 peer,peerOK:=conn.RemoteAddr().(*net.TCPAddr)
 if lease==nil||!ok||!peerOK||actual.AddrPort()!=expected||peer.AddrPort()!=remote{
  err=errors.New("sender: connected upload tuple differs from registration")
  if lease!=nil{err=errors.Join(err,lease.Release())}
  err=errors.Join(err,conn.Close())
  return nil,err
 }
 if l,ok:=lease.(interface{Done()<-chan struct{}});ok{
  select{case <-l.Done():_ = lease.Release();_ = conn.Close();return nil,errors.New("upload registration lost before connection became ready");default:}
 }
 wrapped:=&registeredUploadConn{Conn:conn,lease:lease}
 wrapped.watchLease()
 return wrapped,nil
}

func reserveUploadPort(fd int,local netip.Addr)(netip.AddrPort,error){
 var address syscall.Sockaddr
 if local.Is4(){address=&syscall.SockaddrInet4{Addr:local.As4()}}else if local.Is6(){address=&syscall.SockaddrInet6{Addr:local.As16()}}else{return netip.AddrPort{},errors.New("sender: invalid local address")}
 if err:=syscall.Bind(fd,address);err!=nil{return netip.AddrPort{},err}
 actual,err:=syscall.Getsockname(fd);if err!=nil{return netip.AddrPort{},err}
 var result netip.AddrPort
 switch a:=actual.(type){
 case *syscall.SockaddrInet4:result=netip.AddrPortFrom(netip.AddrFrom4(a.Addr),uint16(a.Port))
 case *syscall.SockaddrInet6:result=netip.AddrPortFrom(netip.AddrFrom16(a.Addr),uint16(a.Port))
 default:return result,fmt.Errorf("sender: unexpected reserved socket address")
 }
 if result.Port()==0||result.Addr()!=local{return netip.AddrPort{},errors.New("sender: local socket reservation differs")}
 return result,nil
}
