// Package resourcewire carries authenticated host measurements across the
// host/jail boundary. The host owns the signing key; the jail receives only a
// pinned public key and read-only sample directory. It grants no host access.
package resourcewire

import(
 "bytes"
 "context"
 "crypto/ed25519"
 "encoding/json"
 "errors"
 "io"
 "os"
 "path/filepath"
 "regexp"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/hostsample"
)
const MaxBytes=16384
var scopePattern=regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$")
type Message struct {
 Version int
 Scope string
 Reading hostsample.Reading
}
type envelope struct{Message json.RawMessage;Signature []byte}

func validate(m Message)error{
 r:=m.Reading
 if m.Version!=3||!scopePattern.MatchString(m.Scope)||r.Storage.At.IsZero()||!r.Storage.At.Equal(r.Pressure.At){return errors.New("invalid resource identity or time")}
 for _,n:=range []int{r.Pressure.CPUPercent,r.Pressure.MemoryPercent,r.Pressure.StoragePercent,r.JailCPU,r.HostCPU,r.JailMemory,r.HostMemoryPressure}{if n<0||n>100{return errors.New("invalid resource pressure")}}
 if !r.JailAccounting&&(r.JailCPU!=0||r.JailMemory!=0){return errors.New("unavailable jail accounting has measurements")}
 if r.Pressure.CPUPercent<r.HostCPU||r.Pressure.MemoryPercent<r.HostMemoryPressure||r.Pressure.CPUPercent<r.JailCPU||r.Pressure.MemoryPercent<r.JailMemory{return errors.New("inconsistent pressure measurement")}
 for _,d:=range []hostsample.Dataset{r.Pool,r.Parent,r.Staging,r.Artifacts,r.Database}{if d.Used<0||d.Available<0||d.Quota<0||d.Used>1<<60||d.Available>1<<60||d.Quota>1<<60{return errors.New("invalid dataset measurement")}}
 if r.Parent.Quota<=0||r.Staging.Quota<=0||r.Artifacts.Quota<=0||r.Database.Quota<=0||r.Staging.Used>r.Parent.Used||r.Artifacts.Used>r.Parent.Used-r.Staging.Used||r.Database.Used>r.Parent.Used-r.Staging.Used-r.Artifacts.Used||r.Storage.ParentUsed!=r.Parent.Used||r.Storage.StagingUsed!=r.Staging.Used||r.Storage.ArtifactUsed!=r.Artifacts.Used||r.Storage.PoolFree!=r.Pool.Available{return errors.New("inconsistent dataset measurement")}
 return nil
}
func Sign(scope string,r hostsample.Reading,key ed25519.PrivateKey)([]byte,error){
 if len(key)!=ed25519.PrivateKeySize{return nil,errors.New("invalid resource signing key")}
 m:=Message{3,scope,r};if e:=validate(m);e!=nil{return nil,e}
 payload,e:=json.Marshal(m);if e!=nil{return nil,e}
 return json.Marshal(envelope{payload,ed25519.Sign(key,payload)})
}
// Verify binds the exact signed bytes to the intended deployment and freshness
// window. Replayed identical timestamps cannot advance the pressure controller.
func Verify(data []byte,scope string,key ed25519.PublicKey,now time.Time,maxAge time.Duration)(hostsample.Reading,error){
 var empty hostsample.Reading;var env envelope;var m Message
 if len(data)>MaxBytes||len(key)!=ed25519.PublicKeySize||!scopePattern.MatchString(scope)||maxAge<=0||maxAge>5*time.Minute{return empty,errors.New("invalid resource verification parameters")}
 if e:=json.Unmarshal(data,&env);e!=nil{return empty,e}
 canonical,e:=json.Marshal(env);if e!=nil||!bytes.Equal(canonical,data)||!ed25519.Verify(key,env.Message,env.Signature){return empty,errors.New("resource signature or envelope invalid")}
 if e=json.Unmarshal(env.Message,&m);e!=nil{return empty,e}
 canonical,e=json.Marshal(m);if e!=nil||!bytes.Equal(canonical,env.Message){return empty,errors.New("noncanonical resource payload")}
 if e=validate(m);e!=nil{return empty,e}
 if m.Scope!=scope||m.Reading.Storage.At.After(now)||now.Sub(m.Reading.Storage.At)>maxAge{return empty,errors.New("wrong scope or stale resource sample")}
 return m.Reading,nil
}
// Publish replaces only the resource sample, never custody files. The
// host-owned directory must be separately provisioned and read-only in jail.
func Publish(dir string,data []byte)error{
 if !filepath.IsAbs(dir)||len(data)==0||len(data)>MaxBytes{return errors.New("invalid resource publication")}
 st,e:=os.Lstat(dir);if e!=nil{return e};if !st.IsDir()||st.Mode().Perm()&0022!=0{return errors.New("resource directory writable by others")}
 f,e:=os.CreateTemp(dir,".sample-");if e!=nil{return e};defer os.Remove(f.Name());defer f.Close()
 if e=f.Chmod(0444);e!=nil{return e};if _,e=f.Write(data);e!=nil{return e};if e=f.Sync();e!=nil{return e};if e=f.Close();e!=nil{return e}
 if e=os.Rename(f.Name(),filepath.Join(dir,"sample.json"));e!=nil{return e}
 d,e:=os.Open(dir);if e!=nil{return e};defer d.Close();return d.Sync()
}
// Reader consumes a bounded signed file through a trusted read-only mount.
type Reader struct{Dir,Scope string; Key ed25519.PublicKey; MaxAge time.Duration}
func(r Reader)Read(ctx context.Context)(hostsample.Reading,error){
 var zero hostsample.Reading
 if e:=ctx.Err();e!=nil{return zero,e}
 if !filepath.IsAbs(r.Dir){return zero,errors.New("invalid sample directory")}
 d,e:=os.Lstat(r.Dir);if e!=nil{return zero,e};if !d.IsDir()||d.Mode().Perm()&0022!=0{return zero,errors.New("untrusted sample directory")}
 path:=filepath.Join(r.Dir,"sample.json");st,e:=os.Lstat(path);if e!=nil{return zero,e};if !st.Mode().IsRegular()||st.Mode().Perm()&0222!=0||st.Size()>MaxBytes{return zero,errors.New("invalid sample file")}
 f,e:=os.Open(path);if e!=nil{return zero,e};defer f.Close()
 data,e:=io.ReadAll(io.LimitReader(f,MaxBytes+1));if e!=nil{return zero,e}
 if e=ctx.Err();e!=nil{return zero,e}
 return Verify(data,r.Scope,r.Key,time.Now(),r.MaxAge)
}
