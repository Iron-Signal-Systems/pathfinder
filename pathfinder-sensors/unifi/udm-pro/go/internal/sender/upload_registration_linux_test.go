//go:build linux

package sender

import (
 "context"
 "errors"
 "net"
 "net/netip"
 "sync/atomic"
 "syscall"
 "testing"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/capture"
)
func TestReserveUploadPort(t *testing.T){
 fd,err:=syscall.Socket(syscall.AF_INET,syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC,syscall.IPPROTO_TCP)
 if err!=nil{t.Fatal(err)}
 defer syscall.Close(fd)
 local:=netip.MustParseAddr("127.0.0.1")
 actual,err:=reserveUploadPort(fd,local)
 if err!=nil||actual.Addr()!=local||actual.Port()==0{t.Fatalf("%v %v",actual,err)}
 // The port is exclusively reserved before a connect can be initiated.
 second,err:=net.ListenTCP("tcp4",net.TCPAddrFromAddrPort(actual))
 if err==nil{second.Close();t.Fatal("reserved port was reused")}
}
type testUploadLease struct{calls atomic.Int32;err error}
func(l *testUploadLease)Release()error{l.calls.Add(1);return l.err}
func TestRegisteredUploadCloseOnce(t *testing.T){
 a,b:=net.Pipe();defer b.Close()
 sentinel:=errors.New("release error")
 lease:=&testUploadLease{err:sentinel}
 c:=&registeredUploadConn{Conn:a,lease:lease}
 for i:=0;i<2;i++{if !errors.Is(c.Close(),sentinel){t.Fatal("release error lost")}}
 if lease.calls.Load()!=1{t.Fatal("lease released multiple times")}
}
func TestRegisteredUploadRejectsAmbiguousEndpoints(t *testing.T){
 calls:=0
 register:=func(context.Context,capture.UploadTuple)(UploadRegistration,error){calls++;return &testUploadLease{},nil}
 for _,remote:=range []netip.AddrPort{netip.MustParseAddrPort("192.0.2.2:0"),netip.MustParseAddrPort("[2001:db8::2]:443"),netip.MustParseAddrPort("192.0.2.1:443")}{
  if _,err:=dialRegisteredUpload(context.Background(),"eth0",netip.MustParseAddr("192.0.2.1"),remote,register);err==nil{t.Fatal("ambiguous endpoint accepted")}
 }
 if calls!=0{t.Fatal("invalid tuple registered")}
}
