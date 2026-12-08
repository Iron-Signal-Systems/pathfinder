package sender

import(
 "context"
 "errors"
 "fmt"
 "net"
 "net/netip"
 "regexp"
 "runtime"
 "strconv"
)

type EgressConfig struct{
 RegistrationSocket string
 Interface string
 // Optional explicit numeric DNS server, IP:port. Empty uses resolv.conf
 // with the same interface-bound DNS socket, not a system libc resolver.
 DNSServer string
}
var egressInterfaceName=regexp.MustCompile(`^[A-Za-z0-9_.-]{1,15}$`)
func(c EgressConfig)Validate()error{
 if c.RegistrationSocket!=""&&(runtime.GOOS!="linux"||c.Interface==""){return errors.New("sender: upload registration requires bound Linux egress")}
 if c.Interface==""{
  if c.DNSServer!=""{return errors.New("sender: egress DNS requires interface")}
  return nil
 }
 if runtime.GOOS!="linux"{return errors.New("sender: explicit interface binding requires Linux")}
 if !egressInterfaceName.MatchString(c.Interface)||c.Interface=="."||c.Interface==".."{return errors.New("sender: invalid egress interface")}
 if c.DNSServer!=""{
  if err:=numericDNS(c.DNSServer);err!=nil{return err}
 }
 return nil
}
func numericDNS(address string)error{
 host,port,err:=net.SplitHostPort(address);if err!=nil{return errors.New("sender: DNS must be numeric IP:port")}
 ip,err:=netip.ParseAddr(host);if err!=nil||ip.IsUnspecified()||ip.IsMulticast()||ip.Zone()!=""{return errors.New("sender: invalid numeric DNS address")}
 p,err:=strconv.ParseUint(port,10,16);if err!=nil||p==0{return errors.New("sender: invalid DNS port")}
 return nil
}

// NewEgressDialer is side-effect free at configuration time. Interface
// existence/up state and bind permissions are checked on every new socket;
// no unbound retry or OS routing changes. PreferGo prevents libc DNS from
// bypassing the bound DNS transport. Static hosts-file lookup is local.
func NewEgressDialer(c EgressConfig)(*net.Dialer,error){
 if err:=c.Validate();err!=nil{return nil,err}
 if c.Interface==""{return &net.Dialer{},nil}
 d,err:=platformEgressDialer(c.Interface);if err!=nil{return nil,err}
 dns,err:=platformEgressDialer(c.Interface);if err!=nil{return nil,err}
 d.Resolver=&net.Resolver{PreferGo:true,StrictErrors:true,Dial:func(ctx context.Context,network,address string)(net.Conn,error){
  if c.DNSServer!=""{address=c.DNSServer}
  if err:=numericDNS(address);err!=nil{return nil,err}
  switch network{case "udp","udp4","udp6","tcp","tcp4","tcp6":default:return nil,fmt.Errorf("sender: unsupported DNS transport %q",network)}
  return dns.DialContext(ctx,network,address)
 }}
 return d,nil
}
