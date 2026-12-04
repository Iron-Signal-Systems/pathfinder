package sensorreceiver

import (
 "crypto/tls"
 "errors"
 "io"
 "os"
 "path/filepath"
 "sync"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/wire/revocation"
)

const maxClientCRLBytes=16<<20
const clientCRLRefresh=time.Second

// ClientRevocation consumes an externally managed, atomically replaced
// local CRL bundle. No HTTP acquisition or PKI writes occur in the receiver.
// A failed refresh blocks authorization until valid proof returns. The
// previously accepted high-water mark is retained in memory across failures.
type ClientRevocation struct{
 mu sync.Mutex
 path string
 roots,intermediates []byte
 checked time.Time
 policy *revocation.RevocationPolicy
 info os.FileInfo
 failure error
}
func OpenClientRevocation(path string,roots,intermediates []byte)(*ClientRevocation,error){
 if !filepath.IsAbs(path)||filepath.Clean(path)!=path{return nil,errors.New("client CRL requires canonical absolute path")}
 c:=&ClientRevocation{path:path,roots:append([]byte(nil),roots...),intermediates:append([]byte(nil),intermediates...)}
 if err:=c.refresh(time.Now());err!=nil{return nil,err}
 return c,nil
}
func(c *ClientRevocation) refresh(now time.Time)error{
 c.checked=now
 fail:=func(err error)error{c.failure=err;return err}
 before,err:=os.Lstat(c.path)
 if err!=nil{return fail(err)}
 if !before.Mode().IsRegular()||before.Mode().Perm()&0022!=0||before.Size()<1||before.Size()>maxClientCRLBytes{return fail(revocation.ErrRevocation)}
 if c.policy!=nil&&c.info!=nil&&os.SameFile(before,c.info)&&before.ModTime().Equal(c.info.ModTime())&&before.Size()==c.info.Size(){
  if !now.Before(c.policy.ExpiresAt()){return fail(revocation.ErrRevocation)}
  c.failure=nil;return nil
 }
 f,err:=os.Open(c.path);if err!=nil{return fail(err)}
 defer f.Close()
 opened,err:=f.Stat();if err!=nil||!os.SameFile(before,opened){return fail(revocation.ErrRevocation)}
 raw,err:=io.ReadAll(io.LimitReader(f,maxClientCRLBytes+1));if err!=nil||len(raw)>maxClientCRLBytes{return fail(revocation.ErrRevocation)}
 after,err:=f.Stat();if err!=nil||after.Size()!=before.Size()||!after.ModTime().Equal(before.ModTime())||int64(len(raw))!=before.Size(){return fail(revocation.ErrRevocation)}
 p,err:=revocation.ParseRevocationPolicy(raw,now);if err!=nil{return fail(err)}
 if err=p.VerifyIssuerChains(c.roots,c.intermediates);err!=nil{return fail(err)}
 if err=p.AdvancesFrom(c.policy);err!=nil{return fail(err)}
 c.policy=p;c.info=before;c.failure=nil
 return nil
}
func(c *ClientRevocation) Verify(state tls.ConnectionState)error{
 now:=time.Now()
 c.mu.Lock()
 if now.Sub(c.checked)>=clientCRLRefresh{_ = c.refresh(now)}
 p,err:=c.policy,c.failure
 c.mu.Unlock()
 if err!=nil{return err}
 for _,chain:=range state.VerifiedChains{
  for _,cert:=range chain{
   if now.Before(cert.NotBefore)||!now.Before(cert.NotAfter){return revocation.ErrRevocation}
  }
 }
 return p.VerifyConnection(state,now)
}
