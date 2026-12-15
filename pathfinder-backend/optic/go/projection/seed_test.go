package projection
import("bytes";"crypto/ed25519";"encoding/hex";"os";"path/filepath";"testing")
func TestCreateSeed(t *testing.T){
 dir:=t.TempDir()
 if e:=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 path:=filepath.Join(dir,"publisher.seed")
 pub,e:=CreateSeed(path);if e!=nil{t.Fatal(e)}
 raw,e:=os.ReadFile(path);if e!=nil||len(raw)!=64{t.Fatal("seed length",e)}
 st,e:=os.Stat(path);if e!=nil||st.Mode().Perm()!=0600{t.Fatal("seed mode",e)}
 seed,e:=hex.DecodeString(string(raw));if e!=nil{t.Fatal(e)}
 if pub!=hex.EncodeToString(ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)){t.Fatal("public key mismatch")}
 if _,e=CreateSeed(path);e==nil{t.Fatal("overwrote seed")}
 after,e:=os.ReadFile(path);if e!=nil||!bytes.Equal(raw,after){t.Fatal("existing seed changed")}
 ack,e:=CreateSeed(filepath.Join(dir,"ack.seed"));if e!=nil||ack==pub{t.Fatal("independent key",e)}
 link:=filepath.Join(dir,"link");if e=os.Symlink(path,link);e!=nil{t.Fatal(e)}
 if _,e=CreateSeed(link);e==nil{t.Fatal("symlink accepted")}
 if e=os.Chmod(dir,0750);e!=nil{t.Fatal(e)}
 if _,e=CreateSeed(filepath.Join(dir,"unsafe"));e==nil{t.Fatal("nonprivate directory accepted")}
}
