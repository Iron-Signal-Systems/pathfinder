//go:build linux || freebsd || darwin

package sender
import(
 "bytes"
 "context"
 "encoding/json"
 "io"
 "math/rand"
 "os"
 "path/filepath"
 "testing"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
)
func TestStreamContainerExactAndCapacity(t *testing.T){
 root:=t.TempDir();dest:=filepath.Join(root,"pool");if err:=os.Mkdir(dest,0700);err!=nil{t.Fatal(err)}
 s,err:=OpenReleaseSpool(filepath.Join(root,"release"),"Gateway","observations","6",32<<20);if err!=nil{t.Fatal(err)}
 var raws [][]byte
 raws=append(raws,bytes.Repeat([]byte("{\"host\":\"example.test\"}\n"),10000))
 // Small incompressible member exercises exact legacy identity fallback.
 raws=append(raws,[]byte("{}\n"))
 p:=&testContainerPublication{root:dest}
 for i,raw:=range raws{
  id:=string(rune('a'+i))
  r,e:=s.Publish(id,raw);if e!=nil{t.Fatal(e)}
  want,encoded,e:=sealVerifiedRelease(r.descriptor(),raw);if e!=nil{t.Fatal(e)}
  n,e:=s.HandoffContainer(context.Background(),dest,8<<20,1,p);if e!=nil||n!=1{t.Fatal(n,e)}
  c:=p.containers[i];f,e:=c.Open();if e!=nil{t.Fatal(e)}
  plan,e:=bulk.ReadManifest(f,bulk.MaxWireBytes);if e!=nil{t.Fatal(e)}
  e=bulk.ReadMemberFrames(f,plan,func(d bulk.Descriptor,b []byte)error{
   if Descriptor(d)!=want||!bytes.Equal(b,encoded){t.Fatal("stream encoding changed exact bytes")}
   return nil
  });f.Close();if e!=nil{t.Fatal(e)}
 }
 // A source too large for the container is never retired.
 rng:=rand.New(rand.NewSource(1));data:=make([]byte,8192);rng.Read(data)
 raw,e:=json.Marshal(map[string][]byte{"x":data});if e!=nil{t.Fatal(e)};raw=append(raw,'\n')
 if _,e=s.Publish("oversized",raw);e!=nil{t.Fatal(e)}
 n,e:=s.HandoffContainer(context.Background(),dest,1024,1,p);if e==nil||n!=0{t.Fatal(n,e)}
 keys,_,e:=s.keysAndUsed();if e!=nil||len(keys)!=1{t.Fatal(keys,e)}
 entries,e:=os.ReadDir(dest);if e!=nil||len(entries)!=2{t.Fatal(entries,e)}
}
func TestStreamReleaseProofRejectsCorruptAndTruncated(t *testing.T){
 raw:=[]byte("{\"x\":1}\n")
 r,e:=releaseFacts("Gateway","observations","6","a",raw);if e!=nil{t.Fatal(e)}
 for _,bad:=range [][]byte{raw[:len(raw)-1],[]byte("{\"x\":2}\n"),[]byte("{bad }\n"),append(append([]byte{},raw...),raw...)}{
  if e=proveReleaseStream(r,bytes.NewReader(bad),io.Discard);e==nil{t.Fatal("corrupt release accepted")}
 }
 if e=proveReleaseStream(r,bytes.NewReader(raw),io.Discard);e!=nil{t.Fatal(e)}
}
