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

type testContainerPublication struct{
 root string
 fail bool
 containers []DurableContainer
}
func(p *testContainerPublication) Existing(r Release)(bool,error){
 for _,c:=range p.containers{
  f,e:=c.Open();if e!=nil{return false,e}
  plan,e:=bulk.ReadManifest(f,bulk.MaxWireBytes);if e!=nil{f.Close();return false,e}
  found:=false
  e=bulk.ReadMembers(f,plan,func(d bulk.Descriptor,b []byte)error{
   if !r.matches(Descriptor(d)){return nil}
   if _,e:=bulk.DecodeMember(d,b);e!=nil{return e}
   found=true;return nil
  })
  e=errors.Join(e,f.Close());if e!=nil{return false,e}
  if found{return true,nil}
 }
 return false,nil
}
func(p *testContainerPublication) Publish(m bulk.Manifest,open func(bulk.Descriptor)(io.ReadCloser,error))(DurableContainer,error){
 if p.fail{return DurableContainer{},errors.New("injected publication failure")}
 c,e:=PublishDurableContainer(p.root,bulk.MaxWireBytes,nil,m,open)
 if e==nil{p.containers=append(p.containers,c)}
 return c,e
}

func TestDirectContainerRollover(t *testing.T){
 base:=t.TempDir()
 root:=filepath.Join(base,"containers");if e:=os.Mkdir(root,0700);e!=nil{t.Fatal(e)}
 s,e:=OpenReleaseSpool(filepath.Join(base,"release"),"Gateway","observations","6",32<<20);if e!=nil{t.Fatal(e)}
 raw:=bytes.Repeat([]byte("{}\n"),100)
 for _,id:=range []string{"a","b","c"}{if _,e=s.Publish(id,raw);e!=nil{t.Fatal(e)}}
 p:=&testContainerPublication{root:root,fail:true}
 if n,e:=s.HandoffContainer(context.Background(),root,8<<20,10,p);e==nil||n!=0{t.Fatal(n,e)}
 keys,_,e:=s.keysAndUsed();if e!=nil||len(keys)!=3{t.Fatal(keys,e)}
 p.fail=false
 if n,e:=s.HandoffContainer(context.Background(),root,8<<20,10,p);e!=nil||n!=3{t.Fatal(n,e)}
 keys,_,e=s.keysAndUsed();if e!=nil||len(keys)!=0{t.Fatal(keys,e)}
 if len(p.containers)!=1||len(p.containers[0].Plan.Manifest.Members)!=3||p.containers[0].Plan.Records!=300{t.Fatal(p.containers)}
 entries,e:=os.ReadDir(root);if e!=nil||len(entries)!=1||entries[0].Name()!=p.containers[0].Plan.ID+".bulk"{t.Fatal(entries,e)}
 // Simulate the same source being replayed after durable publication.
 // Exact existing custody must retire it without a new container.
 if _,e=s.Publish("b",raw);e!=nil{t.Fatal(e)}
 if n,e:=s.HandoffContainer(context.Background(),root,8<<20,10,p);e!=nil||n!=1||len(p.containers)!=1{t.Fatal(n,e,len(p.containers))}
}

func TestDirectContainerRolloverCancellation(t *testing.T){
 base:=t.TempDir()
 root:=filepath.Join(base,"containers");if e:=os.Mkdir(root,0700);e!=nil{t.Fatal(e)}
 s,e:=OpenReleaseSpool(filepath.Join(base,"release"),"Gateway","observations","6",32<<20);if e!=nil{t.Fatal(e)}
 if _,e=s.Publish("a",[]byte("{}\n"));e!=nil{t.Fatal(e)}
 ctx,cancel:=context.WithCancel(context.Background());cancel()
 p:=&testContainerPublication{root:root}
 if n,e:=s.HandoffContainer(ctx,root,8<<20,10,p);e!=nil||n!=0{t.Fatal(n,e)}
 keys,_,e:=s.keysAndUsed();if e!=nil||len(keys)!=1{t.Fatal(keys,e)}
}
