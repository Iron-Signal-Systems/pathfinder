//go:build linux || freebsd || darwin

package sender

import(
 "bytes"
 "context"
 "errors"
 "io"
 "os"
 "path/filepath"
 "testing"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
)

func TestContainerMigrationExactAndResumable(t *testing.T){
 root:=filepath.Join(t.TempDir(),"pool")
 old,e:=OpenPool(root,64<<20);if e!=nil{t.Fatal(e)}
 descriptors:=map[string]Descriptor{}
 encoded:=map[string][]byte{}
 for _,id:=range []string{"a","b","settled"}{
  d,b,e:=Seal("Gateway","observations","6",id,bytes.Repeat([]byte("{}\n"),100));if e!=nil{t.Fatal(e)}
  if _,e=old.Stage(d,b);e!=nil{t.Fatal(e)}
  descriptors[id]=d;encoded[id]=b
 }
 if e=old.Settle(descriptors["settled"],successReceipt(descriptors["settled"]));e!=nil{t.Fatal(e)}
 if _,e=MigrateContainerPool(context.Background(),root,64<<20,8<<20,nil,"Gateway",nil);e==nil{t.Fatal("migration acquired live owner")}
 if e=old.Close();e!=nil{t.Fatal(e)}
 // Simulate interruption after one exact container is published and
 // before the original legacy file is retired.
 p,e:=openContainerPool(root,64<<20,8<<20,nil,"Gateway",true);if e!=nil{t.Fatal(e)}
 d:=descriptors["a"]
 c,e:=p.Publish(bulk.Manifest{Members:[]bulk.Descriptor{bulk.Descriptor(d)}},func(bulk.Descriptor)(io.ReadCloser,error){return io.NopCloser(bytes.NewReader(encoded["a"])),nil});if e!=nil{t.Fatal(e)}
 if e=p.Close();e!=nil{t.Fatal(e)}
 result,e:=MigrateContainerPool(context.Background(),root,64<<20,8<<20,nil,"Gateway",nil);if e!=nil||result.PendingMembers!=2||result.LegacyReceipts!=1||result.Records!=200{t.Fatal(result,e)}
 p,e=OpenContainerPool(root,64<<20,8<<20,nil,"Gateway");if e!=nil{t.Fatal(e)}
 q,e:=p.PendingContainers();if e!=nil||len(q)!=2{t.Fatal(q,e)}
 seen:=map[string]bool{}
 for _,v:=range q{
  f,e:=v.Open();if e!=nil{t.Fatal(e)}
  plan,e:=bulk.ReadManifest(f,bulk.MaxWireBytes);if e!=nil{f.Close();t.Fatal(e)}
  e=bulk.ReadMembers(f,plan,func(d bulk.Descriptor,b []byte)error{
   if seen[d.BatchID]||Descriptor(d)!=descriptors[d.BatchID]||!bytes.Equal(b,encoded[d.BatchID]){return ErrConflict}
   seen[d.BatchID]=true;return nil
  });f.Close();if e!=nil{t.Fatal(e)}
 }
 if !seen["a"]||!seen["b"]{t.Fatal(seen)}
 if _,e=os.Stat(c.Path);e!=nil{t.Fatal("already published container lost",e)}
 if len(p.acks)!=1{t.Fatal("legacy receipt lost")}
 for _,a:=range p.acks{if !a.LegacyReceipts{t.Fatal("missing migration provenance")}}
 if e=p.Close();e!=nil{t.Fatal(e)}
 result,e=MigrateContainerPool(context.Background(),root,64<<20,8<<20,nil,"Gateway",nil);if e!=nil||result.PendingMembers!=0||result.LegacyReceipts!=0{t.Fatal(result,e)}
}

func TestContainerMigrationCorruptionRetainsSource(t *testing.T){
 root:=filepath.Join(t.TempDir(),"pool")
 old,e:=OpenPool(root,64<<20);if e!=nil{t.Fatal(e)}
 d,b,e:=Seal("Gateway","observations","6","bad",[]byte("{}\n"));if e!=nil{t.Fatal(e)}
 if _,e=old.Stage(d,b);e!=nil{t.Fatal(e)}
 path:=old.path(batchKey(d),".batch")
 if e=old.Close();e!=nil{t.Fatal(e)}
 f,e:=os.OpenFile(path,os.O_WRONLY,0);if e!=nil{t.Fatal(e)}
 info,e:=f.Stat();if e!=nil{f.Close();t.Fatal(e)}
 if _,e=f.WriteAt([]byte{b[len(b)-1]^1},info.Size()-1);e!=nil{f.Close();t.Fatal(e)}
 if e=f.Close();e!=nil{t.Fatal(e)}
 if _,e=MigrateContainerPool(context.Background(),root,64<<20,8<<20,nil,"Gateway",nil);e==nil{t.Fatal("corruption migrated")}
 if _,e=os.Stat(path);e!=nil{t.Fatal("original removed",e)}
 if _,e=os.Stat(old.path(batchKey(d),".ack"));!errors.Is(e,os.ErrNotExist){t.Fatal("unexpected receipt",e)}
}
