package main

import(
 "bytes"
 "crypto/ed25519"
 "crypto/rand"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "os"
 "path/filepath"
 "regexp"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/config"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/providers"
)
var safePool=regexp.MustCompile("^[A-Za-z][A-Za-z0-9_.-]{0,127}$")
var safeScope=regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$")
func readBounded(path string)([]byte,error){
 f,e:=os.Open(path);if e!=nil{return nil,e};defer f.Close()
 b,e:=io.ReadAll(io.LimitReader(f,config.MaxConfigBytes+1));if e!=nil{return nil,e};if len(b)>config.MaxConfigBytes{return nil,errors.New("configuration too large")};return b,nil
}
// prepare emits a host-only seed and validated idle runtime config. It
// never modifies an existing file, creates a jail or starts a service.
func prepare(foundation,template,out,scope string)error{
 if !filepath.IsAbs(out)||filepath.Clean(out)!=out||!safeScope.MatchString(scope){return errors.New("invalid preparation destination or scope")}
 fb,e:=readBounded(foundation);if e!=nil{return e};f,e:=config.Decode(bytes.NewReader(fb));if e!=nil{return e}
 if !safePool.MatchString(f.Storage.PoolName)||f.Storage.QuotaGiB>1048576||f.Resources.MemoryMiB>1048576{return errors.New("unsupported provisioning resource range")}
 rb,e:=readBounded(template);if e!=nil{return e}
 marker:=[]byte("REPLACE_WITH_DEPLOYMENT_PUBLIC_KEY")
 if bytes.Count(rb,marker)!=1{return errors.New("fresh runtime template required")}
 pub,key,e:=ed25519.GenerateKey(rand.Reader);if e!=nil{return e}
 rb=bytes.Replace(rb,marker,[]byte(hex.EncodeToString(pub)),1)
 c,e:=config.DecodeRuntime(bytes.NewReader(rb),f,providers.Adapters());if e!=nil{return e}
 if len(c.Collections)!=0{return errors.New("provisioning requires idle configuration")}
 c.Scope=scope
 if c.SocketDir!="/var/run/pathfinder-optic-pg"||c.SocketPort!=5432||c.SampleDir!="/var/db/optic/resource"||c.LockDir!="/var/db/optic/lock"||c.ReceiptDir!="/var/db/optic/receipts"||c.ArtifactDir!="/var/db/optic/artifacts"||c.StagingDir!="/var/db/optic/staging"||c.ZstdPath!="/usr/local/bin/zstd"{return errors.New("template does not match installer mount layout")}
 rb,e=json.MarshalIndent(c,"","  ");if e!=nil{return e}
 if e=os.Mkdir(out,0700);e!=nil{return e}
 s:=f.Storage
 env:=fmt.Sprintf("POOL=%s\nPARENT_GIB=%d\nDATABASE_GIB=%d\nARTIFACTS_GIB=%d\nSTAGING_GIB=%d\nJAIL_GIB=%d\nRUNTIME_GIB=%d\nRECOVERY_GIB=%d\nCPU_PERCENT=%d\nMEMORY_MIB=%d\nREQUIRE_RACCT=%t\nSCOPE=%s\n",s.PoolName,s.QuotaGiB,s.DatabaseGiB,s.ArtifactsGiB,s.StagingGiB,s.JailGiB,s.RuntimeGiB,s.RecoveryGiB,f.Resources.HostCPUPercent,f.Resources.MemoryMiB,f.Resources.RequireRacct,scope)
 for _,v:=range []struct{name string;b []byte}{{"resource.seed",[]byte(hex.EncodeToString(key.Seed())+"\n")},{"foundation.json",fb},{"runtime.json",append(rb,'\n')},{"storage.env",[]byte(env)}}{
  path:=filepath.Join(out,v.name);file,e:=os.OpenFile(path,os.O_WRONLY|os.O_CREATE|os.O_EXCL,0600);if e!=nil{return e};_,e=file.Write(v.b);if e==nil{e=file.Sync()};ce:=file.Close();if e!=nil{return e};if ce!=nil{return ce}
 }
 return nil
}
