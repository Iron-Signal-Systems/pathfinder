//go:build linux

package sender

import (
 "context"
 "net"
 "net/netip"
 "os"
 "path/filepath"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/capture"
)
func TestLocalUploadRegistrationLifecycle(t *testing.T){
 path:=filepath.Join(t.TempDir(),"register.sock")
 listener,err:=net.ListenUnix("unix",&net.UnixAddr{Name:path,Net:"unix"})
 if err!=nil{t.Fatal(err)}
 ctx,cancel:=context.WithCancel(context.Background())
 registry:=&capture.UploadRegistry{}
 done:=make(chan error,1)
 go func(){done<-capture.ServeUploadRegistration(ctx,listener,uint32(os.Geteuid()),registry)}()
 defer func(){cancel();select{case e:=<-done:if e!=nil{t.Error(e)};case <-time.After(time.Second):t.Error("server failed to stop")}}()
 register,err:=LocalUploadRegistrar(path);if err!=nil{t.Fatal(err)}
 tuple:=capture.UploadTuple{Interface:"wlan0",InterfaceIndex:2,LocalMAC:"02:00:00:00:00:01",Local:netip.MustParseAddrPort("192.0.2.1:48064"),Remote:netip.MustParseAddrPort("198.51.100.1:9443")}
 matches:=func()bool{return registry.Snapshot().Matches("wlan0",2,observation.Ethernet{SourceMAC:tuple.LocalMAC},&observation.Network{Protocol:"tcp",SourceIP:"192.0.2.1",DestinationIP:"198.51.100.1"},48064,9443)}
 lease,err:=register(ctx,tuple);if err!=nil{t.Fatal(err)}
 if !matches(){t.Fatal("acknowledged tuple absent")}
 if duplicate,e:=register(ctx,tuple);e==nil{duplicate.Release();t.Fatal("duplicate registration accepted")}
 if err=lease.Release();err!=nil||matches(){t.Fatalf("release %v, still active %t",err,matches())}
 lease,err=register(ctx,tuple);if err!=nil{t.Fatal(err)}
 if err=lease.(*localUploadLease).conn.Close();err!=nil{t.Fatal(err)}
 deadline:=time.Now().Add(time.Second)
 for matches()&&time.Now().Before(deadline){time.Sleep(time.Millisecond)}
 if matches(){t.Fatal("disconnect retained stale registration")}
}
func TestLocalUploadRegistrationRejectsUID(t *testing.T){
 path:=filepath.Join(t.TempDir(),"register.sock")
 listener,err:=net.ListenUnix("unix",&net.UnixAddr{Name:path,Net:"unix"});if err!=nil{t.Fatal(err)}
 ctx,cancel:=context.WithCancel(context.Background());done:=make(chan error,1)
 go func(){done<-capture.ServeUploadRegistration(ctx,listener,uint32(os.Geteuid())+1,&capture.UploadRegistry{})}()
 defer func(){cancel();<-done}()
 register,err:=LocalUploadRegistrar(path);if err!=nil{t.Fatal(err)}
 tuple:=capture.UploadTuple{Interface:"eth0",InterfaceIndex:2,LocalMAC:"02:00:00:00:00:01",Local:netip.MustParseAddrPort("192.0.2.1:12345"),Remote:netip.MustParseAddrPort("192.0.2.2:9443")}
 if lease,err:=register(ctx,tuple);err==nil{lease.Release();t.Fatal("wrong UID accepted")}
}

func TestLocalUploadRegistrationCollectorLossClosesConnection(t *testing.T){
 path:=filepath.Join(t.TempDir(),"register.sock")
 listener,err:=net.ListenUnix("unix",&net.UnixAddr{Name:path,Net:"unix"});if err!=nil{t.Fatal(err)}
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 done:=make(chan error,1)
 registry:=&capture.UploadRegistry{}
 go func(){done<-capture.ServeUploadRegistration(ctx,listener,uint32(os.Geteuid()),registry)}()
 register,err:=LocalUploadRegistrar(path);if err!=nil{t.Fatal(err)}
 lease,err:=register(ctx,capture.UploadTuple{Interface:"eth0",InterfaceIndex:2,LocalMAC:"02:00:00:00:00:01",Local:netip.MustParseAddrPort("192.0.2.1:12345"),Remote:netip.MustParseAddrPort("192.0.2.2:9443")});if err!=nil{t.Fatal(err)}
 a,b:=net.Pipe();defer b.Close()
 c:=&registeredUploadConn{Conn:a,lease:lease}
 defer c.Close()
 // Arm the read deadline while both pipe endpoints are still open.
 if err=b.SetReadDeadline(time.Now().Add(3*time.Second));err!=nil{t.Fatal(err)}
 c.watchLease()
 cancel()
 select{case e:=<-done:if e!=nil{t.Fatal(e)};case <-time.After(time.Second):t.Fatal("server shutdown blocked")}
 var data [1]byte
 if _,err=b.Read(data[:]);err==nil{t.Fatal("network connection survived collector loss")}else if e,ok:=err.(net.Error);ok&&e.Timeout(){t.Fatal("connection did not close promptly")}
 // A new server can accept a fresh lease for the same tuple.
 listener,err=net.ListenUnix("unix",&net.UnixAddr{Name:path,Net:"unix"});if err!=nil{t.Fatal(err)}
 ctx2,stop2:=context.WithCancel(context.Background())
 done2:=make(chan error,1)
 go func(){done2<-capture.ServeUploadRegistration(ctx2,listener,uint32(os.Geteuid()),&capture.UploadRegistry{})}()
 defer func(){stop2();<-done2}()
 next,err:=register(ctx2,capture.UploadTuple{Interface:"eth0",InterfaceIndex:2,LocalMAC:"02:00:00:00:00:01",Local:netip.MustParseAddrPort("192.0.2.1:12345"),Remote:netip.MustParseAddrPort("192.0.2.2:9443")});if err!=nil{t.Fatal(err)}
 if err=next.Release();err!=nil{t.Fatal(err)}
}
