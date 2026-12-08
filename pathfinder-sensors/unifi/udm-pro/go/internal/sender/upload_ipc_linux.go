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
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/capture"
)

type localUploadLease struct{
 conn net.Conn
 once sync.Once
 err error
}
func(l *localUploadLease)Release()error{
 l.once.Do(func(){
  defer l.conn.Close()
  if l.err=l.conn.SetDeadline(time.Now().Add(capture.UploadRegistrationTimeout));l.err!=nil{return}
  if _,l.err=l.conn.Write([]byte{capture.UploadRegistrationRelease});l.err!=nil{return}
  l.err=readUploadACK(l.conn)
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
  return &localUploadLease{conn:conn},nil
 },nil
}
