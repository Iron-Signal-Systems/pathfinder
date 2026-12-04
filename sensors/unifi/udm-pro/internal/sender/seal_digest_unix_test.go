//go:build linux || freebsd || darwin

package sender

import(
 "bytes"
 "os"
 "testing"
)
func TestLinkedSealUsesAcceptedDigestAndPublisherRejectsChangedBytes(t *testing.T){
 c,s:=pipelineFixture(t);c.MaxRecords=10;c.MaxBytes=1024
 w,err:=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
 defer w.Close()
 original:=[]byte("{\"x\":1}\n")
 if _,err=w.Write(original);err!=nil{t.Fatal(err)}
 // A same-size, syntactically valid replacement is not the accepted
 // evidence. The sealed header must retain the original input digest.
 changed:=[]byte("{\"x\":2}\n")
 if _,err=w.file.WriteAt(changed,linkedPrefixBytes);err!=nil{t.Fatal(err)}
 w.mu.Lock();err=w.detachLocked();w.mu.Unlock();if err!=nil{t.Fatal(err)}
 source:=w.pending[0]
 raw,err:=os.ReadFile(source.path);if err!=nil{t.Fatal(err)}
 facts,err:=linkedHeader(Release{SensorID:s.sensor,Stream:s.stream,SchemaVersion:s.version,BatchID:source.id,PayloadSHA256:digest(original),PayloadBytes:len(original),RecordCount:1})
 if err!=nil||!bytes.Equal(raw[:linkedPrefixBytes],facts){t.Fatal("accepted digest was replaced",err)}
 if err=w.publishNext(func(src sourceArtifact)error{return s.publishSealedSource(src,true,&w.releaseAdmission)});err==nil{t.Fatal("changed payload admitted")}
 if _,err=os.Stat(source.path);err!=nil{t.Fatal("unverified source removed",err)}
 keys,_,err:=s.keysAndUsed();if err!=nil||len(keys)!=0{t.Fatal(keys,err)}
}
func TestLinkedSealDigestResetsAcrossBatches(t *testing.T){
 c,s:=pipelineFixture(t);c.MaxBytes=1024
 w,err:=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
 first,second:=[]byte("{\"a\":1}\n"),[]byte("{\"b\":2}\n")
 if _,err=w.Write(first);err!=nil{t.Fatal(err)}
 if _,err=w.Write(second);err!=nil{t.Fatal(err)}
 if err=w.Close();err!=nil{t.Fatal(err)}
 keys,_,err:=s.keysAndUsed();if err!=nil||len(keys)!=2{t.Fatal(keys,err)}
 seen:=map[string]bool{}
 for _,key:=range keys{
  r,raw,err:=s.load(key);if err!=nil||r.PayloadSHA256!=digest(raw){t.Fatal(r,err)}
  seen[string(raw)]=true
 }
 if !seen[string(first)]||!seen[string(second)]{t.Fatal(seen)}
}
