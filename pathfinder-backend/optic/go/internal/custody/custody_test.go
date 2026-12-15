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
 "sync"
 "testing"
)
func fixture(t *testing.T)Store{t.Helper();z,err:=exec.LookPath("zstd");if err!=nil{t.Skip("zstd unavailable")};a,b:=t.TempDir(),t.TempDir();for _,d:=range []string{a,b}{if err:=os.Chmod(d,0700);err!=nil{t.Fatal(err)}};return Store{a,b,z,3}}
func payload(s string)Fetch{return func(w io.Writer)(int64,[32]byte,error){n,err:=io.WriteString(w,s);return int64(n),sha256.Sum256([]byte(s)),err}}
func TestPreserve(t *testing.T){s:=fixture(t);ctx:=context.Background();a,err:=s.Preserve(ctx,1024,1024,payload("source bytes"));if err!=nil{t.Fatal(err)};if a.Reused||a.OriginalBytes!=12||a.StoredBytes<1{t.Fatal(a)};b,err:=s.Preserve(ctx,1024,1024,payload("source bytes"));if err!=nil||!b.Reused||a.SHA256!=b.SHA256{t.Fatal(b,err)};p:=filepath.Join(s.ArtifactDir,hex.EncodeToString(a.SHA256[:])+".zst");if err=os.WriteFile(p,[]byte("corrupt"),0600);err!=nil{t.Fatal(err)};if _,err=s.Preserve(ctx,1024,1024,payload("source bytes"));err==nil{t.Fatal("reused corrupt evidence")};data,_:=os.ReadFile(p);if string(data)!="corrupt"{t.Fatal("overwrote evidence")}}
func TestLimits(t *testing.T){s:=fixture(t);ctx:=context.Background();for _,tc:=range []struct{raw,stored int64;fetch Fetch}{{2,1024,payload("abc")},{1024,1,payload("abc")},{1024,1024,func(w io.Writer)(int64,[32]byte,error){w.Write([]byte("abc"));return 3,[32]byte{},nil}},{1024,1024,func(w io.Writer)(int64,[32]byte,error){w.Write([]byte("abc"));return 0,[32]byte{},errors.New("fetch failed")}}}{if _,err:=s.Preserve(ctx,tc.raw,tc.stored,tc.fetch);err==nil{t.Fatal("accepted invalid input")}};for _,dir:=range []string{s.StagingDir,s.ArtifactDir}{entries,err:=os.ReadDir(dir);if err!=nil||len(entries)!=0{t.Fatal(entries,err)}};if _,err:=s.Preserve(ctx,1024,1024,payload(""));err!=nil{t.Fatal(err)}}
func TestConcurrentDedup(t *testing.T){s:=fixture(t);var wg sync.WaitGroup;for i:=0;i<8;i++{wg.Add(1);go func(){defer wg.Done();if _,err:=s.Preserve(context.Background(),1024,1024,payload("same"));err!=nil{t.Error(err)}}()};wg.Wait();entries,err:=os.ReadDir(s.ArtifactDir);if err!=nil||len(entries)!=1{t.Fatal(entries,err)}}
