//go:build !linux

package sender
import("errors";"net")
func platformEgressDialer(string)(*net.Dialer,error){
 return nil,errors.New("sender: interface binding unavailable on this platform")
}
