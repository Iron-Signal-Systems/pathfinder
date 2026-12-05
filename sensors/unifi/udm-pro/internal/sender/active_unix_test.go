//go:build linux || freebsd || darwin

package sender

import (
 "bytes"
 "errors"
 "os"
 "path/filepath"
 "testing"
 "time"
)
func activeFixture(t *testing.T,limit int64)(ActiveConfig,*ReleaseSpool){
 t.Helper()
 root,err:=filepath.EvalSymlinks(t.TempDir());if err!=nil{t.Fatal(err)}
 s,err:=OpenReleaseSpool(filepath.Join(root,"release"),"Gateway","observations","5",limit);if err!=nil{t.Fatal(err)}
 return ActiveConfig{Root:filepath.Join(root,"active"),MaxBytes:16,MaxRecords:2,RolloverInterval:time.Minute,SyncInterval:time.Second},s
}
func TestActiveSizeTimeAndStableIdentity(t *testing.T){
 c,s:=activeFixture(t,1<<20)
 w,err:=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
 if _,err=OpenActiveWriter(c,s);err==nil{t.Fatal("second producer admitted")}
 raw:=[]byte("{}\n")
 for i:=0;i<2;i++{if n,err:=w.Write(raw);err!=nil||n!=len(raw){t.Fatal(n,err)}}
 a:=w.Stats().BatchID
 if err=w.Maintain(time.Now());err!=nil{t.Fatal(err)}
 if _,err=w.Write(raw);err!=nil{t.Fatal(err)}
 b:=w.Stats().BatchID
 if a==b||a==""||b==""{t.Fatal("identity reused")}
 if err=w.Maintain(time.Now().Add(time.Minute));err!=nil{t.Fatal(err)}
 if w.Stats().Released!=3{t.Fatal(w.Stats())}
 if err=w.Close();err!=nil{t.Fatal(err)}
 keys,_,err:=s.keysAndUsed();if err!=nil||len(keys)!=2{t.Fatal(keys,err)}
 counts:=map[string]int{}
 for _,key:=range keys{r,p,err:=s.load(key);if err!=nil{t.Fatal(err)};if !bytes.Equal(p,bytes.Repeat(raw,r.RecordCount)){t.Fatal("payload changed")};counts[r.BatchID]=r.RecordCount}
 if counts[a]!=2||counts[b]!=1{t.Fatal(counts)}
}
func TestActiveRecoveryAfterPublishedBeforeUnlink(t *testing.T){
 c,s:=activeFixture(t,1<<20)
 w,err:=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
 raw:=[]byte("{}\n")
 if _,err=w.Write(raw);err!=nil{t.Fatal(err)}
 id:=w.Stats().BatchID
 // Simulate power/process interruption after durable release but before
 // active file unlink; do not invoke normal Close.
 if err=w.sealLocked();err!=nil{t.Fatal(err)}
 if _,err=s.Publish(id,raw);err!=nil{t.Fatal(err)}
 if err=w.lock.Close();err!=nil{t.Fatal(err)}
 w,err=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
 if w.Stats().BatchID!=id||!w.Stats().Sealed{t.Fatal(w.Stats())}
 if err=w.Maintain(time.Now());err!=nil{t.Fatal(err)}
 if err=w.Close();err!=nil{t.Fatal(err)}
 keys,_,err:=s.keysAndUsed();if err!=nil||len(keys)!=1{t.Fatal(keys,err)}
 r,b,err:=s.load(keys[0]);if err!=nil||r.BatchID!=id||!bytes.Equal(b,raw){t.Fatal(r,err)}
}
func TestActiveCapacityAndPartialTail(t *testing.T){
 c,s:=activeFixture(t,1<<20)
 // Create an overfull release lane under a later reduced budget.
 big:=append([]byte("{\"x\":\""),bytes.Repeat([]byte("a"),20000)...);big=append(big,[]byte("\"}\n")...)
 if _,err:=s.Publish("old",big);err!=nil{t.Fatal(err)}
 s,err:=OpenReleaseSpool(s.root,s.sensor,s.stream,s.version,poolMetaLimit+1);if err!=nil{t.Fatal(err)}
 w,err:=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
 for i:=0;i<2;i++{if _,err=w.Write([]byte("{}\n"));err!=nil{t.Fatal(err)}}
 id:=w.Stats().BatchID
 if n,err:=w.Write([]byte("{}\n"));n!=0||!errors.Is(err,ErrSpoolCapacity){t.Fatal(n,err)}
 if w.Stats().BatchID!=id||!w.Stats().Sealed||w.Stats().Records!=2{t.Fatal(w.Stats())}
 if err=w.Close();!errors.Is(err,ErrSpoolCapacity){t.Fatal(err)}
 if _,err=os.Stat(filepath.Join(c.Root,id+".sealed"));err!=nil{t.Fatal(err)}
 c2,s2:=activeFixture(t,1<<20)
 w,err=OpenActiveWriter(c2,s2);if err!=nil{t.Fatal(err)}
 if _,err=w.Write([]byte("{}\n"));err!=nil{t.Fatal(err)}
 path:=w.path
 if _,err=w.file.Write([]byte("{"));err!=nil{t.Fatal(err)}
 w.file.Sync();w.file.Close();w.lock.Close()
 if _,err=OpenActiveWriter(c2,s2);err==nil{t.Fatal("partial record accepted")}
 if raw,err:=os.ReadFile(path);err!=nil||!bytes.Equal(raw,[]byte("{}\n{")){t.Fatal(raw,err)}
}
