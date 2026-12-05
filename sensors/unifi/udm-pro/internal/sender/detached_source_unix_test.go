//go:build linux || freebsd || darwin

package sender

import(
 "bytes"
 "os"
 "testing"
)
func TestDetachedSealedSourceProof(t *testing.T){
 c,s:=activeFixture(t,1<<20);c.ManagedReceipts=true;c.LinkReleases=true
 w,err:=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)};defer w.Close()
 raw:=[]byte("{}\n")
 if _,err=w.Write(raw);err!=nil{t.Fatal(err)}
 if err=w.sealLocked();err!=nil{t.Fatal(err)}
 detached:=w.sourceArtifact()
 bad:=detached;bad.count++
 if err=s.publishSealedSource(bad,true,nil);err==nil{t.Fatal("incorrect source count admitted")}
 keys,_,err:=s.keysAndUsed();if err!=nil||len(keys)!=0{t.Fatal(keys,err)}
 if err=s.publishSealedSource(detached,true,nil);err!=nil{t.Fatal(err)}
 keys,_,err=s.keysAndUsed();if err!=nil||len(keys)!=1{t.Fatal(keys,err)}
 facts,b,err:=s.load(keys[0]);if err!=nil||facts.BatchID!=detached.id||!bytes.Equal(b,raw){t.Fatal(facts,err)}
 src,err:=os.Stat(detached.path);if err!=nil{t.Fatal(err)}
 dst,err:=os.Stat(s.path(keys[0]));if err!=nil||!os.SameFile(src,dst){t.Fatal("detached source copied",err)}
}
