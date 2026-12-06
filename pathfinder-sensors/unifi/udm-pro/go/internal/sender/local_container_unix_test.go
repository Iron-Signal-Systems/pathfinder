//go:build linux || freebsd || darwin

package sender

import(
 "bytes"
 "context"
 "io"
 "os"
 "path/filepath"
 "testing"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
)
func TestPreparedContainerNoPayloadCopyAndExactWire(t *testing.T){
 root:=t.TempDir()
 d1,b1,e:=Seal("Gateway","observations","6","a",bytes.Repeat([]byte("{\"a\":1}\n"),1000));if e!=nil{t.Fatal(e)}
 d2,b2,e:=Seal("Gateway","observations","6","b",[]byte("{}\n"));if e!=nil{t.Fatal(e)}
 m:=bulk.Manifest{Members:[]bulk.Descriptor{bulk.Descriptor(d1),bulk.Descriptor(d2)}}
 plan,e:=bulk.BuildPlan(m,bulk.MaxWireBytes);if e!=nil{t.Fatal(e)}
 f,e:=os.CreateTemp(root,".pending-scratch-");if e!=nil{t.Fatal(e)};defer f.Close()
 if _,e=f.Write(b1);e!=nil{t.Fatal(e)};if _,e=f.Write(b2);e!=nil{t.Fatal(e)}
 source,e:=f.Stat();if e!=nil{t.Fatal(e)}
 c,e:=publishPreparedContainer(context.Background(),root,bulk.MaxWireBytes,plan,f);if e!=nil{t.Fatal(e)}
 dest,e:=os.Stat(c.Path);if e!=nil||!os.SameFile(source,dest){t.Fatal("compressed file copied",e)}
 if dest.Size()!=plan.WireBytes+localFooterBytes||c.StoredBytes!=dest.Size(){t.Fatal("local accounting",dest.Size(),c.StoredBytes)}
 if e=os.Remove(f.Name());e!=nil{t.Fatal(e)}
 var want bytes.Buffer
 _,e=bulk.Write(&want,m,bulk.MaxWireBytes,func(d bulk.Descriptor)(io.ReadCloser,error){
  b:=b1;if d.BatchID=="b"{b=b2};return io.NopCloser(bytes.NewReader(b)),nil
 });if e!=nil{t.Fatal(e)}
 c,e=OpenDurableContainer(c.Path,bulk.MaxWireBytes);if e!=nil{t.Fatal(e)}
 r,e:=c.Open();if e!=nil{t.Fatal(e)}
 got,e:=io.ReadAll(r);if e!=nil||!bytes.Equal(got,want.Bytes()){t.Fatal("wire changed",e)}
 at,ok:=r.(io.ReaderAt);if !ok{t.Fatal("missing logical offsets")}
 for _,off:=range []int64{0,1,plan.WireBytes-int64(len(b1)+len(b2))-2,plan.WireBytes-1}{
  b:=make([]byte,16);n,e:=at.ReadAt(b,off)
  if e!=nil&&e!=io.EOF{t.Fatal(e)}
  if !bytes.Equal(b[:n],want.Bytes()[off:off+int64(n)]){t.Fatal("offset mismatch",off)}
 }
 r.Close()
 // Corrupted local footer is not accepted as a legacy or new container.
 broken,e:=os.OpenFile(c.Path,os.O_WRONLY,0);if e!=nil{t.Fatal(e)}
 if _,e=broken.WriteAt([]byte{0},dest.Size()-localFooterBytes);e!=nil{t.Fatal(e)};broken.Close()
 if _,e=OpenDurableContainer(c.Path,bulk.MaxWireBytes);e==nil{t.Fatal("corrupt footer admitted")}
}
func TestPreparedContainerRejectsChangedPayload(t *testing.T){
 root:=t.TempDir();d,b,e:=Seal("Gateway","observations","6","a",[]byte("{}\n"));if e!=nil{t.Fatal(e)}
 m:=bulk.Manifest{Members:[]bulk.Descriptor{bulk.Descriptor(d)}};plan,e:=bulk.BuildPlan(m,bulk.MaxWireBytes);if e!=nil{t.Fatal(e)}
 f,e:=os.CreateTemp(root,".pending-scratch-");if e!=nil{t.Fatal(e)};defer f.Close()
 b[0]^=1;if _,e=f.Write(b);e!=nil{t.Fatal(e)}
 if _,e=publishPreparedContainer(context.Background(),root,bulk.MaxWireBytes,plan,f);e==nil{t.Fatal("changed payload published")}
 if _,e=os.Stat(filepath.Join(root,plan.ID+".bulk"));!os.IsNotExist(e){t.Fatal("unexpected published artifact",e)}
}
