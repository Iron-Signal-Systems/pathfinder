//go:build linux

package sender

import(
 "context"
 "errors"
 "net"
 "net/netip"
 "strconv"
)

func registeredReceiverDialer(c EgressConfig,d *net.Dialer)(func(context.Context,string,string)(net.Conn,error),error){
 register,err:=LocalUploadRegistrar(c.RegistrationSocket);if err!=nil{return nil,err}
 return func(ctx context.Context,network,address string)(net.Conn,error){
  if network!="tcp"&&network!="tcp4"&&network!="tcp6"{return nil,errors.New("invalid registered receiver transport")}
  host,portText,err:=net.SplitHostPort(address);if err!=nil{return nil,err}
  port,err:=strconv.ParseUint(portText,10,16);if err!=nil||port==0{return nil,errors.New("invalid receiver port")}
  var peers []netip.Addr
  if ip,e:=netip.ParseAddr(host);e==nil{peers=[]netip.Addr{ip}}else{
   peers,err=d.Resolver.LookupNetIP(ctx,"ip",host);if err!=nil{return nil,err}
  }
  link,err:=net.InterfaceByName(c.Interface);if err!=nil{return nil,err}
  addrs,err:=link.Addrs();if err!=nil{return nil,err}
  var failures error
  for _,peer:=range peers{
   if ctx.Err()!=nil{return nil,ctx.Err()}
   peer=peer.Unmap()
   if !peer.IsGlobalUnicast()||network=="tcp4"&&!peer.Is4()||network=="tcp6"&&!peer.Is6(){continue}
   var local netip.Addr
   count:=0
   for _,a:=range addrs{
    p,e:=netip.ParsePrefix(a.String());if e!=nil{continue}
    ip:=p.Addr().Unmap()
    if ip.IsGlobalUnicast()&&ip.BitLen()==peer.BitLen()&&ip!=peer{local=ip;count++}
   }
   // Never guess when multiple source addresses are available.
   if count!=1{failures=errors.Join(failures,errors.New("registered receiver requires a unique source address per family"));continue}
   conn,e:=dialRegisteredUpload(ctx,c.Interface,local,netip.AddrPortFrom(peer,uint16(port)),register)
   if e==nil{return conn,nil}
   failures=errors.Join(failures,e)
  }
  if failures==nil{failures=errors.New("no eligible registered receiver endpoint")}
  return nil,failures
 },nil
}
