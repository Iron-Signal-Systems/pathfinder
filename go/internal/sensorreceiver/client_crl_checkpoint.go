package sensorreceiver

import (
 "bytes"
 "errors"
 "io"
 "os"
 "path/filepath"
 "syscall"
)

type clientCRLCheckpoint struct{path string;lock *os.File;raw []byte}
func ownedByProcess(i os.FileInfo)bool{
 s,ok:=i.Sys().(*syscall.Stat_t)
 return ok&&int(s.Uid)==os.Geteuid()
}
func openClientCRLCheckpoint(dir string)(*clientCRLCheckpoint,error){
 if !filepath.IsAbs(dir)||filepath.Clean(dir)!=dir||dir=="/"{return nil,errors.New("private absolute CRL state directory required")}
 real,err:=filepath.EvalSymlinks(dir)
 if err!=nil||real!=dir{return nil,errors.New("unsafe CRL state directory")}
 i,err:=os.Lstat(dir)
 if err!=nil||!i.IsDir()||i.Mode().Perm()!=0700||!ownedByProcess(i){return nil,errors.New("CRL state directory must be receiver-owned mode 0700")}
 lock,err:=os.OpenFile(filepath.Join(dir,".lock"),os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW,0600)
 if err!=nil{return nil,err}
 i,err=lock.Stat()
 if err!=nil||!i.Mode().IsRegular()||i.Mode().Perm()!=0600||!ownedByProcess(i){lock.Close();return nil,errors.New("unsafe CRL state lock")}
 if err=syscall.Flock(int(lock.Fd()),syscall.LOCK_EX|syscall.LOCK_NB);err!=nil{lock.Close();return nil,err}
 return &clientCRLCheckpoint{path:filepath.Join(dir,"accepted.pem"),lock:lock},nil
}
func(c *clientCRLCheckpoint) close(){_ = c.lock.Close()}
func readCheckpoint(path string)([]byte,error){
 i,err:=os.Lstat(path);if err!=nil{return nil,err}
 if !i.Mode().IsRegular()||i.Mode().Perm()!=0600||!ownedByProcess(i)||i.Size()<1||i.Size()>maxClientCRLBytes{return nil,errors.New("unsafe CRL checkpoint")}
 f,err:=os.Open(path);if err!=nil{return nil,err};defer f.Close()
 j,err:=f.Stat();if err!=nil||!os.SameFile(i,j){return nil,errors.New("CRL checkpoint changed")}
 raw,err:=io.ReadAll(io.LimitReader(f,maxClientCRLBytes+1))
 if err!=nil||int64(len(raw))!=i.Size(){return nil,errors.New("CRL checkpoint read failed")}
 return raw,nil
}
func(c *clientCRLCheckpoint) publish(raw []byte)error{
 parent:=filepath.Dir(c.path)
 syncDir:=func()error{d,e:=os.Open(parent);if e!=nil{return e};return errors.Join(d.Sync(),d.Close())}
 if bytes.Equal(raw,c.raw){return syncDir()}
 f,err:=os.CreateTemp(parent,".candidate-");if err!=nil{return err}
 defer os.Remove(f.Name())
 n,err:=f.Write(raw);if err==nil&&n!=len(raw){err=io.ErrShortWrite}
 if err==nil{err=f.Sync()}
 if err=errors.Join(err,f.Close());err!=nil{return err}
 if err=os.Rename(f.Name(),c.path);err!=nil{return err}
 c.raw=append(c.raw[:0],raw...)
 return syncDir()
}
