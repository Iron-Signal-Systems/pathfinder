// Package custody preserves complete source entities in a content-addressed store.
package custody

import (
 "context"
 "crypto/sha256"
 "encoding/hex"
 "errors"
 "io"
 "os"
 "os/exec"
 "path/filepath"
 "strconv"
)

type Receipt struct { SHA256 [32]byte; OriginalBytes, StoredBytes int64; Reused bool }
type Store struct { StagingDir, ArtifactDir, ZstdPath string; Level int }
type Fetch func(io.Writer) (int64, [32]byte, error)

type bounded struct { dst io.Writer; remaining int64 }
func (b *bounded) Write(p []byte) (int,error) {
 if int64(len(p)) > b.remaining { return 0, errors.New("custody byte limit exceeded") }
 n,err := b.dst.Write(p); b.remaining -= int64(n); return n,err
}

// Directories must be provisioned, owned and protected by the OPTIC installer.
// Staging and artifacts may be separate ZFS datasets. Only the final link uses
// two paths within the artifact dataset. No evidence is replaced or deleted.
func (s Store) Preserve(ctx context.Context, rawLimit, storedLimit int64, fetch Fetch) (Receipt,error) {
 if fetch == nil || rawLimit < 1 || rawLimit > 1<<30 || storedLimit < 1 || storedLimit > 2<<30 || s.Level < 1 || s.Level > 19 || !filepath.IsAbs(s.ZstdPath) { return Receipt{},errors.New("invalid custody parameters") }
 for _,dir := range []string{s.StagingDir,s.ArtifactDir} { if err:=privateDir(dir); err!=nil { return Receipt{},err } }
 raw,err:=os.CreateTemp(s.StagingDir,".raw-"); if err!=nil { return Receipt{},err }
 defer os.Remove(raw.Name()); defer raw.Close()
 h:=sha256.New(); w:=&bounded{io.MultiWriter(raw,h),rawLimit}
 count,digest,err:=fetch(w); if err!=nil { return Receipt{},err }
 if count!=rawLimit-w.remaining || count<0 || hex.EncodeToString(digest[:])!=hex.EncodeToString(h.Sum(nil)) { return Receipt{},errors.New("source receipt mismatch") }
 if _,err=raw.Seek(0,io.SeekStart);err!=nil{return Receipt{},err}
 dest:=filepath.Join(s.ArtifactDir,hex.EncodeToString(digest[:])+".zst")
 // Identical bytes may already have been preserved. Verify before reuse.
 if _,err=os.Lstat(dest);err==nil { return s.existing(ctx,dest,count,digest,storedLimit) } else if !os.IsNotExist(err) {return Receipt{},err}
 tmp,err:=os.CreateTemp(s.ArtifactDir,".compressed-");if err!=nil{return Receipt{},err}
 defer os.Remove(tmp.Name());defer tmp.Close()
 out:=&bounded{tmp,storedLimit}
 cmd:=s.command(ctx,"-q","-c","-T1","-"+strconv.Itoa(s.Level));cmd.Stdin=raw;cmd.Stdout=out
 if err=cmd.Run();err!=nil{return Receipt{},errors.New("artifact compression failed")}
 if err=tmp.Sync();err!=nil{return Receipt{},err};if err=tmp.Close();err!=nil{return Receipt{},err}
 stored,err:=s.verify(ctx,tmp.Name(),count,digest,storedLimit);if err!=nil{return Receipt{},err}
 if err=ctx.Err();err!=nil{return Receipt{},err}
 if err=os.Link(tmp.Name(),dest);err!=nil {if os.IsExist(err){return s.existing(ctx,dest,count,digest,storedLimit)};return Receipt{},err}
 // If syncing fails, leave the published name for reconciliation, never unlink it.
 if err=syncDir(s.ArtifactDir);err!=nil{return Receipt{},err}
 return Receipt{digest,count,stored,false},nil
}

func privateDir(path string) error {
 if !filepath.IsAbs(path){return errors.New("custody directory must be absolute")}
 st,err:=os.Lstat(path);if err!=nil{return err}
 if !st.IsDir() || st.Mode().Perm()&0077!=0{return errors.New("custody directory must be private and not a symlink")};return nil
}
func(s Store) command(ctx context.Context,args ...string)*exec.Cmd{
 cmd:=exec.CommandContext(ctx,s.ZstdPath,args...);cmd.Env=[]string{"LANG=C","LC_ALL=C"};return cmd
}
func(s Store) verify(ctx context.Context,path string,count int64,digest [32]byte,limit int64)(int64,error){
 st,err:=os.Lstat(path);if err!=nil{return 0,err}
 if !st.Mode().IsRegular() || st.Mode().Perm()&0077!=0 || st.Size()<1 || st.Size()>limit{return 0,errors.New("invalid compressed artifact")}
 f,err:=os.Open(path);if err!=nil{return 0,err};defer f.Close()
 h:=sha256.New();out:=&bounded{h,count}
 cmd:=s.command(ctx,"-q","-d","-c","-M128MB");cmd.Stdin=f;cmd.Stdout=out
 if err=cmd.Run();err!=nil || out.remaining!=0 || hex.EncodeToString(h.Sum(nil))!=hex.EncodeToString(digest[:]){return 0,errors.New("artifact verification failed")}
 return st.Size(),nil
}
func(s Store) existing(ctx context.Context,path string,count int64,digest [32]byte,limit int64)(Receipt,error){
 n,err:=s.verify(ctx,path,count,digest,limit);if err!=nil{return Receipt{},err}
 if err=syncDir(s.ArtifactDir);err!=nil{return Receipt{},err};return Receipt{digest,count,n,true},nil
}
func syncDir(path string)error{f,err:=os.Open(path);if err!=nil{return err};defer f.Close();return f.Sync()}

// VerifyReceipt rechecks a published artifact against an exact terminal
// receipt before replay. It never trusts a content-addressed filename alone.
func(s Store)VerifyReceipt(ctx context.Context,r Receipt)error{
 if r.OriginalBytes<0||r.OriginalBytes>1<<30||r.StoredBytes<1||r.StoredBytes>2<<30||!filepath.IsAbs(s.ZstdPath){return errors.New("invalid custody receipt")}
 if err:=privateDir(s.ArtifactDir);err!=nil{return err}
 p:=filepath.Join(s.ArtifactDir,hex.EncodeToString(r.SHA256[:])+".zst")
 n,err:=s.verify(ctx,p,r.OriginalBytes,r.SHA256,r.StoredBytes);if err!=nil{return err};if n!=r.StoredBytes{return errors.New("stored byte count mismatch")};return syncDir(s.ArtifactDir)
}
