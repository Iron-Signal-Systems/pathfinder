//go:build linux

package main

import (
 "context"
 "errors"
 "fmt"
 "io"
 "net"
 "os"
 "path/filepath"
 "syscall"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/capture"
)

// The installer must create a private, root-owned runtime directory.
// Refuse stale socket paths instead of unlinking an unknown listener.
func openRegistrationSocket(path string)(*net.UnixListener,error){
 if os.Geteuid()!=0{return nil,errors.New("registration socket requires root service")}
 dir:=filepath.Dir(path)
 if real,err:=filepath.EvalSymlinks(dir);err!=nil||real!=dir{return nil,errors.New("registration directory must be real")}
 for p:=dir;;p=filepath.Dir(p){
  info,err:=os.Lstat(p);if err!=nil{return nil,err}
  st,ok:=info.Sys().(*syscall.Stat_t)
  if !ok||st.Uid!=0||!info.IsDir()||info.Mode().Perm()&0022!=0||p==dir&&info.Mode().Perm()&0077!=0{return nil,errors.New("unsafe registration directory ownership or permissions")}
  if p=="/"{break}
 }
 l,err:=net.ListenUnix("unix",&net.UnixAddr{Name:path,Net:"unix"})
 if err!=nil{return nil,err}
 if err=os.Chmod(path,0600);err!=nil{l.Close();return nil,err}
 return l,nil
}
func runRegisteredCapture(ctx context.Context,path string,opts capture.Options,diagnostics io.Writer)error{
 listener,err:=openRegistrationSocket(path);if err!=nil{return err}
 registry:=&capture.UploadRegistry{}
 opts.UploadRegistry=registry
 child,cancel:=context.WithCancel(ctx);defer cancel()
 done:=make(chan error,1)
 go func(){
  e:=capture.ServeUploadRegistration(child,listener,0,registry)
  if e!=nil{fmt.Fprintf(diagnostics,"PATHFINDER_UPLOAD_REGISTRATION_FAILED %v\n",e);cancel()}
  done<-e
 }()
 err=capture.Observe(child,opts)
 cancel()
 return errors.Join(err,<-done)
}
