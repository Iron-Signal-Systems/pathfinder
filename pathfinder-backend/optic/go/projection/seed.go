package projection

import(
 "crypto/ed25519"
 "crypto/rand"
 "encoding/hex"
 "errors"
 "os"
 "path/filepath"
 "syscall"
)

// CreateSeed generates a single private signing seed in a previously
// provisioned private owner directory. It never overwrites existing keys.
// Only the public key leaves the operation. A partial failure requires
// owner inspection, never silent regeneration.
func CreateSeed(path string)(string,error){
 if !filepath.IsAbs(path)||filepath.Clean(path)!=path||path=="/"{return "",errors.New("invalid absolute seed path")}
 dir:=filepath.Dir(path)
 resolved,e:=filepath.EvalSymlinks(dir);if e!=nil||resolved!=dir{return "",errors.New("untrusted seed directory")}
 st,e:=os.Lstat(dir);if e!=nil||!st.IsDir()||st.Mode().Perm()!=0700{return "",errors.New("private seed directory required")}
 owner,ok:=st.Sys().(*syscall.Stat_t);if !ok||owner.Uid!=uint32(os.Geteuid()){return "",errors.New("seed directory must belong to signing identity")}
 pub,key,e:=ed25519.GenerateKey(rand.Reader);if e!=nil{return "",e}
 f,e:=os.OpenFile(path,os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW,0600);if e!=nil{return "",e}
 if e=f.Chmod(0600);e==nil{_,e=f.WriteString(hex.EncodeToString(key.Seed()))}
 if e==nil{e=f.Sync()}
 ce:=f.Close();if e!=nil{return "",e};if ce!=nil{return "",ce}
 d,e:=os.Open(dir);if e!=nil{return "",e};defer d.Close()
 if e=d.Sync();e!=nil{return "",e}
 return hex.EncodeToString(pub),nil
}
