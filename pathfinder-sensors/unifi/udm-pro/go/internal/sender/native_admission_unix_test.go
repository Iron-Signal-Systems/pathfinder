//go:build linux || freebsd || darwin

package sender
import(
 "bytes"
 "context"
 "path/filepath"
 "testing"
 "time"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
)
func TestNativeProducerTypedAdmission(t *testing.T){
 root,err:=filepath.EvalSymlinks(t.TempDir());if err!=nil{t.Fatal(err)}
 spool,err:=OpenReleaseSpool(filepath.Join(root,"release"),"Gateway","observations","6",1<<20);if err!=nil{t.Fatal(err)}
 w,err:=OpenActiveWriter(ActiveConfig{Root:filepath.Join(root,"active"),MaxBytes:4096,MaxRecords:2,RolloverInterval:time.Minute,SyncInterval:time.Second},spool);if err!=nil{t.Fatal(err)}
 store,err:=NewRetryingProducerStore(w,context.Background(),time.Second,time.Millisecond);if err!=nil{t.Fatal(err)}
 if _,err=store.Write([]byte("{bad}\n"));err==nil{t.Fatal("raw input bypassed validation")}
 if _,err=store.Write([]byte("{}\n{}\n"));err==nil{t.Fatal("multiple lines admitted")}
 at:=time.Unix(1796390400,123).UTC()
 r:=v6.Record{SchemaVersion:"6",Kind:"other_l2",SensorID:"Gateway",Interface:"eth0"}
 expected:=r;want,err:=v6.AppendNative(nil,&expected,at);if err!=nil{t.Fatal(err)};want=append(want,'\n')
 buf,err:=store.WriteNativeObservation(&r,at,make([]byte,0,4096));if err!=nil{t.Fatal(err)}
 if !bytes.Equal(buf,want)||w.Stats().Records!=1{t.Fatal("typed admission changed evidence")}
 r.SchemaVersion="5"
 if _,err=store.WriteNativeObservation(&r,at,buf);err==nil{t.Fatal("invalid native version admitted")}
 if w.Stats().Records!=1{t.Fatal("invalid input mutated custody")}
 if err=w.Close();err!=nil{t.Fatal(err)}
 keys,_,err:=spool.keysAndUsed();if err!=nil||len(keys)!=1{t.Fatal(keys,err)}
 _,raw,err:=spool.load(keys[0]);if err!=nil||!bytes.Equal(raw,want){t.Fatal("released bytes differ",err)}
}
