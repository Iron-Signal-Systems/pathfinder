//go:build linux

package sender
import("fmt";"net";"syscall")

func platformEgressDialer(name string)(*net.Dialer,error){
 return &net.Dialer{Control:func(network,address string,raw syscall.RawConn)error{
  iface,err:=net.InterfaceByName(name)
  if err!=nil{return fmt.Errorf("sender: egress interface %s unavailable: %w",name,err)}
  if iface.Flags&net.FlagUp==0{return fmt.Errorf("sender: egress interface %s is down",name)}
  var bindErr error
  if err=raw.Control(func(fd uintptr){
   bindErr=syscall.SetsockoptString(int(fd),syscall.SOL_SOCKET,syscall.SO_BINDTODEVICE,name+"\x00")
  });err!=nil{return err}
  if bindErr!=nil{return fmt.Errorf("sender: bind egress interface %s: %w",name,bindErr)}
  return nil
 }},nil
}
