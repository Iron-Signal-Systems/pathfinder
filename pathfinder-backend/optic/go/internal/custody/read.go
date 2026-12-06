package custody

import (
 "context"
 "crypto/sha256"
 "encoding/hex"
 "errors"
 "io"
 "os"
 "path/filepath"
)

// ReadVerified streams the original entity once. The consumer must read to
// EOF, stage only private data, and delay sealing until this function returns
// success (including decompressor exit status). No raw disk copy is made.
func(s Store)ReadVerified(ctx context.Context,r Receipt,consume func(io.Reader)error)error{
 if consume==nil||r.OriginalBytes<0||r.OriginalBytes>1<<30||r.StoredBytes<1||r.StoredBytes>2<<30||!filepath.IsAbs(s.ZstdPath){return errors.New("invalid artifact read")}
 if e:=privateDir(s.ArtifactDir);e!=nil{return e}
 path:=filepath.Join(s.ArtifactDir,hex.EncodeToString(r.SHA256[:])+".zst")
 st,e:=os.Lstat(path);if e!=nil{return e}
 if !st.Mode().IsRegular()||st.Mode().Perm()&0077!=0||st.Size()!=r.StoredBytes{return errors.New("artifact stored identity mismatch")}
 f,e:=os.Open(path);if e!=nil{return e};defer f.Close()
 opened,e:=f.Stat();if e!=nil||!os.SameFile(st,opened)||opened.Size()!=r.StoredBytes{return errors.New("artifact replaced")}
 cmd:=s.command(ctx,"-q","-d","-c","-M128MB");cmd.Stdin=f
 pipe,e:=cmd.StdoutPipe();if e!=nil{return e}
 if e=cmd.Start();e!=nil{return e}
 waited:=false
 defer func(){if !waited{_ = cmd.Process.Kill();_ = pipe.Close();_ = cmd.Wait()}}()
 h:=sha256.New()
 limited:=&io.LimitedReader{R:pipe,N:r.OriginalBytes+1}
 stream:=io.TeeReader(limited,h)
 if e=consume(stream);e!=nil{return e}
 var probe [1]byte
 n,e:=stream.Read(probe[:]);if n!=0||e!=io.EOF||limited.N!=1{return errors.New("artifact stream length or EOF mismatch")}
 e=cmd.Wait();waited=true
 if e!=nil||ctx.Err()!=nil||hex.EncodeToString(h.Sum(nil))!=hex.EncodeToString(r.SHA256[:]){return errors.New("artifact stream verification failed")}
 return nil
}
