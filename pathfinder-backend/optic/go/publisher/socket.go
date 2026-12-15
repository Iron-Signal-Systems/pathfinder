package publisher

import (
 "errors"
 "os"
 "os/user"
 "path/filepath"
 "strconv"
 "syscall"
)

// The existing FreeBSD SoR uses PostgreSQL's standard /tmp socket.
// Permit only the exact root-owned sticky directory and a socket owned
// by the local postgres OS account. Sticky ownership protects the
// socket name against replacement by unrelated unprivileged accounts.
// This does not permit writable custody directories or arbitrary
// writable socket paths. The database still requires reviewed peer HBA.
func validateDatabaseSocket(dir,sock string)error{
 if filepath.Dir(sock)!=dir{return errors.New("publisher socket path mismatch")}
 resolved,e:=filepath.EvalSymlinks(dir)
 if e!=nil||resolved!=dir{return errors.New("untrusted publisher socket directory")}
 d,e:=os.Lstat(dir);if e!=nil||!d.IsDir(){return errors.New("publisher socket directory missing")}
 ds,ok:=d.Sys().(*syscall.Stat_t);if !ok{return errors.New("socket directory owner unavailable")}
 st,e:=os.Lstat(sock);if e!=nil||st.Mode()&os.ModeSocket==0{return errors.New("publisher database socket missing")}
 if d.Mode().Perm()&0022==0{return nil}
 ss,ok:=st.Sys().(*syscall.Stat_t);if !ok{return errors.New("socket owner unavailable")}
 pg,e:=user.Lookup("postgres");if e!=nil{return errors.New("postgres OS identity unavailable")}
 uid,e:=strconv.ParseUint(pg.Uid,10,32);if e!=nil||uid==0{return errors.New("invalid postgres OS identity")}
 return validateStickySocket(dir,d.Mode(),ds.Uid,ss.Uid,uint32(uid))
}
func validateStickySocket(dir string,mode os.FileMode,dirUID,socketUID,postgresUID uint32)error{
 if dir!="/tmp"||mode&os.ModeSticky==0||mode.Perm()!=0777||dirUID!=0||postgresUID==0||socketUID!=postgresUID{return errors.New("unsafe shared publisher database socket")}
 return nil
}
