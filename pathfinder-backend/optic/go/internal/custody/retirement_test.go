package custody
import(
 "context"
 "encoding/hex"
 "errors"
 "os"
 "path/filepath"
 "testing"
)
func TestArtifactRetirementRecovery(t *testing.T){
 s:=fixture(t);ctx:=context.Background()
 r,e:=s.Preserve(ctx,1024,1024,payload("retirement proof"));if e!=nil{t.Fatal(e)}
 src:=filepath.Join(s.ArtifactDir,hex.EncodeToString(r.SHA256[:])+".zst")
 if e=s.MoveRetired(ctx,17,r);e!=nil{t.Fatal(e)}
 if _,e=os.Lstat(src);!errors.Is(e,os.ErrNotExist){t.Fatal("original remains",e)}
 if e=s.MoveRetired(ctx,17,r);e!=nil{t.Fatal("restart after rename",e)}
 if e=s.PurgeRetired(ctx,17,r);e!=nil{t.Fatal(e)}
 if e=s.PurgeRetired(ctx,17,r);e!=nil{t.Fatal("restart after unlink",e)}
 if e=s.MoveRetired(ctx,17,r);e==nil{t.Fatal("missing move accepted")}
 fresh,e:=s.Preserve(ctx,1024,1024,payload("retirement proof"));if e!=nil||fresh.Reused{t.Fatal(fresh,e)}
 if e=s.PurgeRetired(ctx,17,r);e!=nil{t.Fatal(e)}
 if e=s.VerifyReceipt(ctx,fresh);e!=nil{t.Fatal("old purge affected new artifact",e)}
 if e=os.WriteFile(src,[]byte("corrupt"),0600);e!=nil{t.Fatal(e)}
 if e=s.MoveRetired(ctx,18,fresh);e==nil{t.Fatal("corrupt artifact retired")}
 if data,e:=os.ReadFile(src);e!=nil||string(data)!="corrupt"{t.Fatal("corrupt artifact changed",e)}
}
