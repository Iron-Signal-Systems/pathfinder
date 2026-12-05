//go:build linux || freebsd || darwin

package sender

import(
 "context"
 "errors"
 "io"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/storage"
)

// Retain the exact caller-owned bytes during bounded waiting. No copying,
// background queue, or retry of partial/uncertain writes. The time bound
// covers retry waiting, not a kernel filesystem operation already admitted.
func retryUnaccepted(ctx context.Context,limit,interval time.Duration,b []byte,write func([]byte)(int,error),eligible func(error)bool,retried,expired func())(int,error){
 return retryUnacceptedWithWake(ctx,limit,interval,b,func(b []byte)(int,error,<-chan struct{}){
  n,err:=write(b);return n,err,nil
 },eligible,retried,expired)
}
func retryUnacceptedWithWake(ctx context.Context,limit,interval time.Duration,b []byte,write func([]byte)(int,error,<-chan struct{}),eligible func(error)bool,retried,expired func())(int,error){
 deadline:=time.Now().Add(limit)
 for{
  n,err,wake:=write(b)
  if err==nil{if n!=len(b){return n,io.ErrShortWrite};return n,nil}
  if n!=0||!eligible(err){return n,err}
  remaining:=time.Until(deadline)
  if ctx.Err()!=nil||remaining<=0{expired();return 0,errors.Join(storage.ErrAdmissionTimeout,err,ctx.Err())}
  wait:=interval;if remaining<wait{wait=remaining}
  timer:=time.NewTimer(wait)
  select{
  case <-ctx.Done():timer.Stop();expired();return 0,errors.Join(storage.ErrAdmissionTimeout,err,ctx.Err())
  case <-timer.C:
  case <-wake:timer.Stop()
  }
  if !time.Now().Before(deadline)||ctx.Err()!=nil{expired();return 0,errors.Join(storage.ErrAdmissionTimeout,err,ctx.Err())}
  retried()
 }
}
