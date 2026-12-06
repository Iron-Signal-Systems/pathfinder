//go:build freebsd || linux

package catalog

import (
 "bytes"
 "encoding/json"
 "errors"
 "io"
 "os"
 "path/filepath"
 "syscall"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/archive/go/custody"
)

// AlreadyRegistered validates the acknowledgment without another SQL
// transaction. Database restoration requires explicit reconciliation.
func(c *Consumer)AlreadyRegistered(key string)(bool,error){
 if c==nil||!validKey(key){return false,custody.ErrConflict}
 path:=filepath.Join(c.cfg.AckRoot,key+AckSuffix)
 fd,e:=syscall.Open(path,syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK,0)
 if errors.Is(e,os.ErrNotExist){return false,nil};if e!=nil{return false,e}
 f:=os.NewFile(uintptr(fd),path);defer f.Close()
 i,e:=f.Stat();if e!=nil{return false,e}
 if !i.Mode().IsRegular()||i.Mode().Perm()!=0440||i.Size()<1||i.Size()>4096{return false,custody.ErrConflict}
 raw,e:=io.ReadAll(io.LimitReader(f,4097));if e!=nil{return false,e}
 bundle,e:=custody.ReadCatalogBundle(c.cfg.ArchiveRoot,c.cfg.CompletionRoot,c.cfg.ProofRoot,key);if e!=nil{return false,e}
 a:=Ack{Format:AckFormat,Key:key,ManifestSHA256:digest(bundle.ManifestText),ProofSHA256:digest(bundle.ProofText),MembershipSHA256:digest(bundle.MembershipText)}
 expected,e:=json.Marshal(a);if e!=nil{return false,e}
 if !bytes.Equal(raw,expected){return false,custody.ErrConflict}
 if e=syncDir(c.cfg.AckRoot);e!=nil{return false,e}
 return true,nil
}
