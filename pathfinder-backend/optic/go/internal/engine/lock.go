//go:build linux || freebsd

package engine

import (
 "errors"
 "os"
 "path/filepath"
 "syscall"
)

// acquireLock serializes the local service and its startup recovery. The
// installer must provision a private, trusted directory on persistent storage
// and ensure only this service identity has write access. Never unlink the
// lock file: another owner may already hold its inode.
func acquireLock(dir string)(*os.File,error){
 if !filepath.IsAbs(dir){return nil,errors.New("invalid runtime lock directory")}
 st,err:=os.Lstat(dir);if err!=nil{return nil,err}
 if !st.IsDir()||st.Mode().Perm()&0077!=0{return nil,errors.New("runtime lock directory not private")}
 path:=filepath.Join(dir,"acquisition.lock")
 fd,err:=syscall.Open(path,syscall.O_RDWR|syscall.O_CREAT|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC,0600);if err!=nil{return nil,err}
 f:=os.NewFile(uintptr(fd),path)
 st,err=f.Stat();if err!=nil||!st.Mode().IsRegular()||st.Mode().Perm()!=0600{f.Close();return nil,errors.New("invalid runtime lock file")}
 if err=syscall.Flock(fd,syscall.LOCK_EX|syscall.LOCK_NB);err!=nil{f.Close();return nil,errors.New("acquisition runtime already owned or lock unavailable")}
 return f,nil
}
