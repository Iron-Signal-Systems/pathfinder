//go:build linux || freebsd || darwin

package sender

import (
 "bytes"
 "io"
 "os"
 "path/filepath"
 "testing"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
)

func TestDurableContainerExactWireReplay(t *testing.T){
 root:=filepath.Join(t.TempDir(),"containers");if err:=os.Mkdir(root,0700);err!=nil{t.Fatal(err)}
 d,b,err:=Seal("Gateway","observations","6","a",[]byte("{}\n"));if err!=nil{t.Fatal(err)}
 m:=bulk.Manifest{Members:[]bulk.Descriptor{bulk.Descriptor(d)}}
 opens:=0
 source:=func(bulk.Descriptor)(io.ReadCloser,error){opens++;return io.NopCloser(bytes.NewReader(b)),nil}
 c,err:=PublishDurableContainer(root,bulk.MaxWireBytes,nil,m,source);if err!=nil{t.Fatal(err)}
 reopened,err:=OpenDurableContainer(c.Path,bulk.MaxWireBytes);if err!=nil||reopened.Plan.ID!=c.Plan.ID{t.Fatal(reopened,err)}
 f,err:=reopened.Open();if err!=nil{t.Fatal(err)}
 defer f.Close()
 plan,err:=bulk.ReadManifest(f,bulk.MaxWireBytes);if err!=nil{t.Fatal(err)}
 if err=bulk.ReadMembers(f,plan,func(_ bulk.Descriptor,v []byte)error{if !bytes.Equal(v,b){return ErrConflict};return nil});err!=nil{t.Fatal(err)}
 replay,err:=PublishDurableContainer(root,bulk.MaxWireBytes,nil,m,source);if err!=nil||replay.Path!=c.Path||opens!=1{t.Fatal(replay,opens,err)}
}
func TestDurableContainerRejectsCorruptSource(t *testing.T){
 root:=filepath.Join(t.TempDir(),"containers");if err:=os.Mkdir(root,0700);err!=nil{t.Fatal(err)}
 d,b,err:=Seal("Gateway","observations","6","a",[]byte("{}\n"));if err!=nil{t.Fatal(err)}
 b[len(b)-1]^=1
 m:=bulk.Manifest{Members:[]bulk.Descriptor{bulk.Descriptor(d)}}
 if _,err=PublishDurableContainer(root,bulk.MaxWireBytes,nil,m,func(bulk.Descriptor)(io.ReadCloser,error){return io.NopCloser(bytes.NewReader(b)),nil});err==nil{t.Fatal("corrupt source published")}
 entries,err:=os.ReadDir(root);if err!=nil||len(entries)!=0{t.Fatal(entries,err)}
}
