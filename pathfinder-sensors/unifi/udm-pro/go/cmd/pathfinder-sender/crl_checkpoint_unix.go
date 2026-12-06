//go:build linux || freebsd || darwin

package main

import(
 "bytes"
 "errors"
 "io"
 "os"
 "path/filepath"
 "syscall"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/sender"
)

// checkpointCRL preserves the exact signed accepted bundle, including
// expired prior lists for monotonic comparison. The checkpoint directory
// is an operator-protected trust boundary, not a defense against root
// deleting or restoring the whole directory.
func checkpointCRL(path string,g *credentialGeneration,checkOnly bool)error{
 if !validPath(path)||g==nil{return errors.New("invalid CRL checkpoint")}
 parent:=filepath.Dir(path)
 if err:=privateDirectory(parent);err!=nil{return err}
 info,err:=os.Stat(parent);if err!=nil{return err}
 st,ok:=info.Sys().(*syscall.Stat_t)
 if !ok||int(st.Uid)!=os.Geteuid(){return errors.New("CRL checkpoint directory must be sender-owned")}
 if !checkOnly{
  f,err:=os.OpenFile(path+".lock",os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW,0600);if err!=nil{return err}
  defer f.Close()
  i,err:=f.Stat();if err!=nil{return err}
  s,ok:=i.Sys().(*syscall.Stat_t)
  if !ok||!i.Mode().IsRegular()||i.Mode().Perm()&0077!=0||int(s.Uid)!=os.Geteuid(){return errors.New("unsafe CRL checkpoint lock")}
  if err=syscall.Flock(int(f.Fd()),syscall.LOCK_EX);err!=nil{return err}
 }
 prior,err:=readCredential(path,true)
 if err!=nil{
  // readCredential rejects unresolved paths without preserving ENOENT;
  // only an actual absent pathname permits first provisioning.
  if _,e:=os.Lstat(path);!errors.Is(e,os.ErrNotExist){return err}
 }else{
  old,err:=sender.ParseHistoricalRevocationPolicy(prior);if err!=nil{return err}
  if err=old.VerifyIssuerChains(g.caPEM,g.intermediatePEM);err!=nil{return err}
  if err=g.policy.AdvancesFrom(old);err!=nil{return err}
  if bytes.Equal(prior,g.crlPEM){
   if checkOnly{return nil}
   // A previous publication may have returned a directory-sync failure.
   // Re-establish the durable namespace boundary even on identical retry.
   dir,err:=os.Open(parent);if err!=nil{return err}
   return errors.Join(dir.Sync(),dir.Close())
  }
 }
 if checkOnly{return nil}
 f,err:=os.CreateTemp(parent,".crl-checkpoint-");if err!=nil{return err}
 defer os.Remove(f.Name())
 n,err:=f.Write(g.crlPEM)
 if err==nil&&n!=len(g.crlPEM){err=io.ErrShortWrite}
 if err==nil{err=f.Sync()}
 if err=errors.Join(err,f.Close());err!=nil{return err}
 if err=os.Rename(f.Name(),path);err!=nil{return err}
 dir,err:=os.Open(parent);if err!=nil{return err}
 return errors.Join(dir.Sync(),dir.Close())
}
