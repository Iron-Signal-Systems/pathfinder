//go:build !linux

package sender

import("context";"errors";"net")
func registeredReceiverDialer(EgressConfig,*net.Dialer)(func(context.Context,string,string)(net.Conn,error),error){
 return nil,errors.New("registered receiver transport requires Linux")
}
