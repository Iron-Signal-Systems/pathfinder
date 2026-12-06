//go:build linux || freebsd || darwin

package sensorc1
import("os";"path/filepath";"syscall";"errors")
func lockLiveState(root string)(func(),error){
 f,err:=os.OpenFile(filepath.Join(root,".lock"),os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW,0600);if err!=nil{return nil,err}
 info,err:=f.Stat();if err!=nil||!info.Mode().IsRegular()||info.Mode().Perm()!=0600{f.Close();return nil,errors.New("C1 live: unsafe state lock")}
 if err=syscall.Flock(int(f.Fd()),syscall.LOCK_EX|syscall.LOCK_NB);err!=nil{f.Close();return nil,err}
 return func(){_ = syscall.Flock(int(f.Fd()),syscall.LOCK_UN);_ = f.Close()},nil
}
