package custody

import(
 "context"
 "encoding/hex"
 "errors"
 "os"
 "path/filepath"
 "strconv"
)

// MoveRetired and PurgeRetired are called only by the exclusive engine
// owner, under a durable database retirement fence. The original pathname
// is never removed by PurgeRetired; a new generation may reuse that digest.
func(s Store)retirementPaths(id int64,r Receipt)(string,string,error){
 if id<1||r.OriginalBytes<0||r.OriginalBytes>1<<30||r.StoredBytes<1||r.StoredBytes>2<<30||!filepath.IsAbs(s.ZstdPath){return "","",errors.New("invalid retirement identity")}
 if e:=privateDir(s.ArtifactDir);e!=nil{return "","",e}
 name:=hex.EncodeToString(r.SHA256[:])+".zst"
 return filepath.Join(s.ArtifactDir,name),filepath.Join(s.ArtifactDir,".retiring-"+strconv.FormatInt(id,10)+"-"+name),nil
}
func(s Store)MoveRetired(ctx context.Context,id int64,r Receipt)error{
 src,dst,e:=s.retirementPaths(id,r);if e!=nil{return e}
 _,se:=os.Lstat(src);_,de:=os.Lstat(dst)
 if se!=nil&&!errors.Is(se,os.ErrNotExist){return se};if de!=nil&&!errors.Is(de,os.ErrNotExist){return de}
 if se==nil&&de==nil{return errors.New("retirement paths both exist")}
 if se!=nil&&de!=nil{return errors.New("retirement source and recovery file missing")}
 path:=src;if de==nil{path=dst}
 n,e:=s.verify(ctx,path,r.OriginalBytes,r.SHA256,r.StoredBytes);if e!=nil{return e};if n!=r.StoredBytes{return errors.New("retirement byte count mismatch")}
 if e=ctx.Err();e!=nil{return e}
 if path==src{if e=os.Rename(src,dst);e!=nil{return e}}
 return syncDir(s.ArtifactDir)
}
func(s Store)PurgeRetired(ctx context.Context,id int64,r Receipt)error{
 _,dst,e:=s.retirementPaths(id,r);if e!=nil{return e}
 st,e:=os.Lstat(dst);if errors.Is(e,os.ErrNotExist){return syncDir(s.ArtifactDir)};if e!=nil{return e}
 if !st.Mode().IsRegular()||st.Mode().Perm()&0077!=0||st.Size()!=r.StoredBytes{return errors.New("invalid retirement recovery file")}
 if e=ctx.Err();e!=nil{return e}
 if e=os.Remove(dst);e!=nil{return e};return syncDir(s.ArtifactDir)
}
