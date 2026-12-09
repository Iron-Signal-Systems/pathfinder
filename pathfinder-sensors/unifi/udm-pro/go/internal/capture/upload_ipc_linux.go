//go:build linux

package capture

import (
 "bufio"
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "io"
 "net"
 "sync"
 "syscall"
 "time"
)

const UploadRegistrationMaxBytes=4096
const UploadRegistrationTimeout=5*time.Second
const UploadRegistrationACK byte=1
const UploadRegistrationRelease byte=2

// ServeUploadRegistration accepts a pre-bound, access-controlled Unix
// stream listener. The caller owns the secure directory and socket path.
// Only the specified OS UID is trusted (production must use the dedicated
// sender/root UID). A peer UID is not proof against a compromised root.
func ServeUploadRegistration(ctx context.Context,listener *net.UnixListener,uid uint32,registry *UploadRegistry)error{
 if listener==nil||registry==nil{return errors.New("missing upload registration listener or registry")}
 defer listener.Close()
 var wg sync.WaitGroup
 slots:=make(chan struct{},256)
 done:=make(chan struct{})
 defer func(){close(done);wg.Wait()}()
 go func(){select{case <-ctx.Done():listener.Close();case <-done:}}()
 for{
  conn,err:=listener.AcceptUnix()
  if err!=nil{
   if ctx.Err()!=nil{return nil}
   return err
  }
  select{
  case slots<-struct{}{}:
   wg.Add(1)
   go func(){defer wg.Done();defer func(){<-slots}();serveUploadPeer(ctx,done,conn,uid,registry)}()
  default:conn.Close()
  }
 }
}
func peerUID(conn *net.UnixConn)(uint32,error){
 raw,err:=conn.SyscallConn();if err!=nil{return 0,err}
 var cred *syscall.Ucred
 var sockErr error
 if err=raw.Control(func(fd uintptr){cred,sockErr=syscall.GetsockoptUcred(int(fd),syscall.SOL_SOCKET,syscall.SO_PEERCRED)});err!=nil{return 0,err}
 if sockErr!=nil{return 0,sockErr}
 if cred==nil||cred.Pid<=0{return 0,errors.New("missing peer credentials")}
 return cred.Uid,nil
}
func serveUploadPeer(ctx context.Context,serverDone <-chan struct{},conn *net.UnixConn,uid uint32,registry *UploadRegistry){
 defer conn.Close()
 actual,err:=peerUID(conn);if err!=nil||actual!=uid{return}
 finished:=make(chan struct{})
 defer close(finished)
 go func(){select{case <-ctx.Done():conn.Close();case <-serverDone:conn.Close();case <-finished:}}()
 if err=conn.SetDeadline(time.Now().Add(UploadRegistrationTimeout));err!=nil{return}
 reader:=bufio.NewReaderSize(conn,UploadRegistrationMaxBytes)
 raw,err:=reader.ReadSlice('\n');if err!=nil||len(raw)>UploadRegistrationMaxBytes{return}
 decoder:=json.NewDecoder(bytes.NewReader(raw));decoder.DisallowUnknownFields()
 var t UploadTuple
 if err=decoder.Decode(&t);err!=nil{return}
 var extra any
 if decoder.Decode(&extra)!=io.EOF{return}
 if ctx.Err()!=nil{return}
 lease,err:=registry.Register(t);if err!=nil{return}
 defer lease.Release()
 if _,err=conn.Write([]byte{UploadRegistrationACK});err!=nil{return}
 if err=conn.SetDeadline(time.Time{});err!=nil{return}
 command,err:=reader.ReadByte()
 if err!=nil||command!=UploadRegistrationRelease{return}
 lease.Release()
 if conn.SetWriteDeadline(time.Now().Add(UploadRegistrationTimeout))!=nil{return}
 conn.Write([]byte{UploadRegistrationACK})
}
