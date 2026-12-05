package sensorreceiver

import (
 "crypto/tls"
 "context"
 "bytes"
 "log"
 "errors"
 "io"
 "os"
 "path/filepath"
 "sync"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/revocation"
)

const maxClientCRLBytes=16<<20
const clientCRLRefresh=time.Second

// ClientRevocation consumes an externally managed, atomically replaced
// local CRL bundle. No HTTP acquisition or PKI writes occur in the receiver.
// A failed refresh blocks authorization until valid proof returns. The
// previously accepted high-water mark is retained in memory across failures.
type ClientRevocation struct{
 mu sync.RWMutex
 path string
 roots,intermediates []byte
 checked time.Time
 policy *revocation.RevocationPolicy
 info os.FileInfo
 failure error
 checkpoint *clientCRLCheckpoint
}
func OpenClientRevocation(path,stateDir string,roots,intermediates []byte,source *ClientCRLSource)(*ClientRevocation,error){
 if !filepath.IsAbs(path)||filepath.Clean(path)!=path{return nil,errors.New("client CRL requires canonical absolute path")}
 cp,err:=openClientCRLCheckpoint(stateDir);if err!=nil{return nil,err}
 c:=&ClientRevocation{path:path,roots:append([]byte(nil),roots...),intermediates:append([]byte(nil),intermediates...),checkpoint:cp}
 if path==cp.path{cp.close();return nil,errors.New("seed and checkpoint must be distinct")}
 prior,err:=readCheckpoint(cp.path)
 if err!=nil&&!errors.Is(err,os.ErrNotExist){cp.close();return nil,err}
 if len(prior)>0{
  c.policy,err=revocation.ParseHistoricalRevocationPolicy(prior)
  if err==nil{err=c.policy.VerifyIssuerChains(c.roots,c.intermediates)}
  if err!=nil{cp.close();return nil,err}
  cp.raw=prior
 }
 if source!=nil&&len(prior)>0{err=c.accept(prior,time.Now())}else{err=c.refresh(time.Now())}
 if err!=nil&&source!=nil{
  ctx,cancel:=context.WithTimeout(context.Background(),15*time.Second)
  raw,e:=source.fetch(ctx);cancel()
  if e==nil{err=c.accept(raw,time.Now())}else{err=e}
 }
 if err!=nil{cp.close();return nil,err}
 return c,nil
}
func(c *ClientRevocation) Close(){c.checkpoint.close()}
// Startup and the sole maintenance goroutine serialize candidates.
func(c *ClientRevocation) accept(raw []byte,now time.Time)error{
 p,err:=revocation.ParseRevocationPolicy(raw,now);if err!=nil{return err}
 if err=p.VerifyIssuerChains(c.roots,c.intermediates);err!=nil{return err}
 c.mu.RLock();prior:=c.policy;c.mu.RUnlock()
 if err=p.AdvancesFrom(prior);err!=nil{return err}
 if err=c.checkpoint.publish(raw);err!=nil{
  // Disk publication may have advanced before a directory sync failed.
  // Stop authorizing and retain the newer signed high-water mark.
  c.mu.Lock();c.policy=p;c.failure=err;c.mu.Unlock();return err
 }
 c.mu.Lock();c.policy=p;c.failure=nil;c.mu.Unlock()
 return nil
}
func(c *ClientRevocation) Maintain(ctx context.Context,source *ClientCRLSource,interval time.Duration){
 if source==nil{interval=clientCRLRefresh}
 tick:=time.NewTicker(interval);defer tick.Stop()
 failed:=false
 for{
  var err error
  if source==nil{err=c.refresh(time.Now())}else{
   var raw []byte
   raw,err=source.fetch(ctx)
   if err==nil{
    c.mu.RLock();healthy:=c.failure==nil;c.mu.RUnlock()
    if !bytes.Equal(raw,c.checkpoint.raw)||!healthy{err=c.accept(raw,time.Now())}
   }
   // A failed remote fetch does not extend a valid cached CRL's NextUpdate.
  }
  if err!=nil&&!failed{log.Print("PATHFINDER_CLIENT_CRL refresh rejected or unavailable")}
  if err==nil&&failed{log.Print("PATHFINDER_CLIENT_CRL refresh recovered")}
  failed=err!=nil
  select{case <-ctx.Done():return;case <-tick.C:}
 }
}
func(c *ClientRevocation) refresh(now time.Time)error{
 c.checked=now
 fail:=func(err error)error{c.mu.Lock();c.failure=err;c.mu.Unlock();return err}
 before,err:=os.Lstat(c.path)
 if err!=nil{return fail(err)}
 if !before.Mode().IsRegular()||before.Mode().Perm()&0022!=0||before.Size()<1||before.Size()>maxClientCRLBytes{return fail(revocation.ErrRevocation)}
 if c.policy!=nil&&c.info!=nil&&os.SameFile(before,c.info)&&before.ModTime().Equal(c.info.ModTime())&&before.Size()==c.info.Size(){
  c.mu.Lock();defer c.mu.Unlock()
  if !now.Before(c.policy.ExpiresAt()){c.failure=revocation.ErrRevocation;return c.failure}
  if c.failure!=nil{return c.failure};return nil
 }
 f,err:=os.Open(c.path);if err!=nil{return fail(err)}
 defer f.Close()
 opened,err:=f.Stat();if err!=nil||!os.SameFile(before,opened){return fail(revocation.ErrRevocation)}
 raw,err:=io.ReadAll(io.LimitReader(f,maxClientCRLBytes+1));if err!=nil||len(raw)>maxClientCRLBytes{return fail(revocation.ErrRevocation)}
 after,err:=f.Stat();if err!=nil||after.Size()!=before.Size()||!after.ModTime().Equal(before.ModTime())||int64(len(raw))!=before.Size(){return fail(revocation.ErrRevocation)}
 if err=c.accept(raw,now);err!=nil{return fail(err)}
 c.info=before
 return nil
}
func(c *ClientRevocation) Verify(state tls.ConnectionState)error{
 now:=time.Now()
 c.mu.RLock();p,err:=c.policy,c.failure;c.mu.RUnlock()
 if err!=nil{return err}
 for _,chain:=range state.VerifiedChains{
  for _,cert:=range chain{
   if now.Before(cert.NotBefore)||!now.Before(cert.NotAfter){return revocation.ErrRevocation}
  }
 }
 return p.VerifyConnection(state,now)
}
