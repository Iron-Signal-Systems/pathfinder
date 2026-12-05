//go:build linux || freebsd || darwin

package sender

import(
 "bytes"
 "context"
 "errors"
 "testing"
 "time"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/storage"
)
func TestRetryUnacceptedExactBytesAndPartialFailure(t *testing.T){
 raw:=[]byte("{}\n");calls,retries,expired:=0,0,0
 eligible:=func(e error)bool{return errors.Is(e,ErrSpoolCapacity)}
 n,err:=retryUnaccepted(context.Background(),time.Second,time.Millisecond,raw,func(b []byte)(int,error){
  calls++;if !bytes.Equal(b,raw){t.Fatal("record changed")}
  if calls<3{return 0,ErrSpoolCapacity};return len(b),nil
 },eligible,func(){retries++},func(){expired++})
 if err!=nil||n!=len(raw)||calls!=3||retries!=2||expired!=0{t.Fatal(n,err,calls,retries,expired)}
 calls=0
 n,err=retryUnaccepted(context.Background(),time.Second,time.Millisecond,raw,func([]byte)(int,error){calls++;return 1,ErrSpoolCapacity},eligible,func(){retries++},func(){expired++})
 if n!=1||!errors.Is(err,ErrSpoolCapacity)||errors.Is(err,storage.ErrAdmissionTimeout)||calls!=1{t.Fatal(n,err,calls)}
}
func TestRetryUnacceptedCancellationAndDeadline(t *testing.T){
 for _,cancelled:=range []bool{false,true}{
  ctx,cancel:=context.WithCancel(context.Background())
  if cancelled{cancel()}
  expired:=0
  n,err:=retryUnaccepted(ctx,10*time.Millisecond,time.Millisecond,[]byte("{}\n"),func([]byte)(int,error){return 0,ErrPipelineCapacity},func(e error)bool{return errors.Is(e,ErrSpoolCapacity)},func(){},func(){expired++})
  cancel()
  if n!=0||!errors.Is(err,storage.ErrAdmissionTimeout)||expired!=1{t.Fatal(n,err,expired)}
 }
}
