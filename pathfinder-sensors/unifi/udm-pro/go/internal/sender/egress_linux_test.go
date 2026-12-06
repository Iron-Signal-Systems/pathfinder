//go:build linux

package sender
import("context";"errors";"net";"strings";"syscall";"testing";"time")
func TestEgressConfiguration(t *testing.T){
 for _,c:=range []EgressConfig{{DNSServer:"192.0.2.1:53"},{Interface:"../bad"},{Interface:"wlan0",DNSServer:"resolver:53"},{Interface:"wlan0",DNSServer:"192.0.2.1:0"}}{
  if _,err:=NewEgressDialer(c);err==nil{t.Fatal("invalid egress config accepted",c)}
 }
 d,err:=NewEgressDialer(EgressConfig{});if err!=nil||d.Control!=nil||d.Resolver!=nil{t.Fatal("default route behavior changed",err)}
 d,err=NewEgressDialer(EgressConfig{Interface:"wlan0",DNSServer:"192.0.2.1:53"});if err!=nil||d.Control==nil||d.Resolver==nil||!d.Resolver.PreferGo{t.Fatal("missing explicit egress",err)}
}
func TestMissingEgressNeverFallsBack(t *testing.T){
 l,err:=net.Listen("tcp4","127.0.0.1:0");if err!=nil{t.Fatal(err)};defer l.Close()
 d,err:=NewEgressDialer(EgressConfig{Interface:"pfmissing999"});if err!=nil{t.Fatal(err)}
 ctx,cancel:=context.WithTimeout(context.Background(),time.Second);defer cancel()
 c,err:=d.DialContext(ctx,"tcp4",l.Addr().String())
 if c!=nil{c.Close();t.Fatal("unbound fallback")}
 if err==nil||!strings.Contains(err.Error(),"egress interface"){t.Fatal(err)}
}
func TestBoundLoopbackSocket(t *testing.T){
 l,err:=net.Listen("tcp4","127.0.0.1:0");if err!=nil{t.Fatal(err)};defer l.Close()
 d,err:=NewEgressDialer(EgressConfig{Interface:"lo"});if err!=nil{t.Fatal(err)}
 ctx,cancel:=context.WithTimeout(context.Background(),time.Second);defer cancel()
 c,err:=d.DialContext(ctx,"tcp4",l.Addr().String())
 if errors.Is(err,syscall.EPERM)||errors.Is(err,syscall.EACCES){t.Skip("socket binding permission unavailable")}
 if err!=nil{t.Fatal(err)};defer c.Close()
}
