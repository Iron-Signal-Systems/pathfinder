package sender
import(
 "errors"
 "net"
 "testing"
 "time"
)
func TestValidityConnectionCannotExtendDeadline(t *testing.T){
 a,b:=net.Pipe();defer a.Close();defer b.Close()
 until:=time.Now().Add(25*time.Millisecond)
 c:=&validityConn{Conn:a,until:until}
 if err:=c.SetDeadline(time.Time{});err!=nil{t.Fatal(err)}
 if err:=c.SetReadDeadline(time.Now().Add(time.Hour));err!=nil{t.Fatal(err)}
 if _,err:=c.Read(make([]byte,1));err==nil{t.Fatal("expired read did not fail")}
 if _,err:=c.Write([]byte("x"));!errors.Is(err,ErrRevocation){t.Fatal("expired write",err)}
}
