//go:build linux

package sender

import (
 "context"
 "encoding/json"
 "errors"
 "io"
 "net"
 "path/filepath"
 "sync"
 "sync/atomic"
 "syscall"
 "os"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/capture"
)

type localUploadLease struct{
 conn net.Conn
 once sync.Once
 err error
 done chan struct{}
 responseErr error // written before done is closed
 releasing atomic.Bool
}
func(l *localUploadLease)Done()<-chan struct{}{return l.done}
func(l *localUploadLease)watch(){
 defer close(l.done)
 defer l.conn.Close()
 l.responseErr=readUploadACK(l.conn)
 if l.responseErr==nil&&!l.releasing.Load(){l.responseErr=errors.New("unexpected upload lease response")}
}
func(l *localUploadLease)Release()error{
 l.once.Do(func(){
  defer l.conn.Close()
  l.releasing.Store(true)
  select{case <-l.done:l.err=l.responseErr;return;default:}
  if l.err=l.conn.SetDeadline(time.Now().Add(capture.UploadRegistrationTimeout));l.err!=nil{return}
  if _,l.err=l.conn.Write([]byte{capture.UploadRegistrationRelease});l.err!=nil{return}
  <-l.done
  l.err=l.responseErr
 })
 return l.err
}
func readUploadACK(conn net.Conn)error{
 var b [1]byte
 if _,err:=io.ReadFull(conn,b[:]);err!=nil{return err}
 if b[0]!=capture.UploadRegistrationACK{return errors.New("invalid upload registration acknowledgement")}
 return nil
}

// LocalUploadRegistrar requires a trusted local socket path. Filesystem
// ownership and directory policy are enforced by deployment integration.
// Closing the socket without a release also retires the server-side lease.
func LocalUploadRegistrar(path string)(RegisterUpload,error){
 if !filepath.IsAbs(path)||filepath.Clean(path)!=path||path=="/"{return nil,errors.New("invalid upload registration socket path")}
 return func(ctx context.Context,t capture.UploadTuple)(UploadRegistration,error){
  ctx,cancel:=context.WithTimeout(ctx,capture.UploadRegistrationTimeout);defer cancel()
  conn,err:=(&net.Dialer{}).DialContext(ctx,"unix",path)
  if err!=nil{return nil,err}
  // The private path is not sufficient by itself; authenticate the
  // collector OS identity on the connected socket before sending a tuple.
  unix,okUnix:=conn.(*net.UnixConn)
  if !okUnix{conn.Close();return nil,errors.New("unexpected registration socket type")}
  rawConn,e:=unix.SyscallConn();if e!=nil{conn.Close();return nil,e}
  var peer *syscall.Ucred
  var peerErr error
  if e=rawConn.Control(func(fd uintptr){peer,peerErr=syscall.GetsockoptUcred(int(fd),syscall.SOL_SOCKET,syscall.SO_PEERCRED)});e!=nil||peerErr!=nil||peer==nil||peer.Pid<=0||peer.Uid!=uint32(os.Geteuid()){conn.Close();return nil,errors.New("untrusted upload registration peer")}
  ok:=false
  defer func(){if !ok{conn.Close()}}()
  deadline,_:=ctx.Deadline()
  if err=conn.SetDeadline(deadline);err!=nil{return nil,err}
  stop:=context.AfterFunc(ctx,func(){conn.Close()})
  defer stop()
  raw,err:=json.Marshal(t);if err!=nil{return nil,err}
  if len(raw)+1>capture.UploadRegistrationMaxBytes{return nil,errors.New("upload registration too large")}
  if _,err=conn.Write(append(raw,'\n'));err!=nil{return nil,err}
  if err=readUploadACK(conn);err!=nil{return nil,err}
  if !stop()||ctx.Err()!=nil{return nil,errors.New("upload registration cancelled")}
  if err=conn.SetDeadline(time.Time{});err!=nil{return nil,err}
  ok=true
  lease:=&localUploadLease{conn:conn,done:make(chan struct{})}
  go lease.watch()
  return lease,nil
 },nil
}
