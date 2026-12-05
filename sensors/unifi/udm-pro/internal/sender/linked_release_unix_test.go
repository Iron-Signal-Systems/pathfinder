//go:build linux || freebsd || darwin

package sender

import(
 "bytes"
 "context"
 "errors"
 "os"
 "path/filepath"
 "testing"
 "time"
)

func TestLinkedReleaseCrashReplayAndSameInode(t *testing.T){
 c,s:=activeFixture(t,1<<20)
 c.ManagedReceipts=true;c.LinkReleases=true
 w,err:=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
 raw:=[]byte("{}\n")
 if _,err=w.Write(raw);err!=nil{t.Fatal(err)}
 id:=w.id
 if err=w.sealLocked();err!=nil{t.Fatal(err)}
 facts,proof,err:=w.readActiveFacts();if err!=nil||facts.PayloadSHA256!=digest(raw){t.Fatal(facts,err)}
 src,err:=os.Stat(w.path);if err!=nil{t.Fatal(err)}
 if err=s.publishLinkedRelease(w.path,facts,proof,&w.releaseAdmission);err!=nil{t.Fatal(err)}
 dst,err:=os.Stat(s.path(batchKey(facts.descriptor())))
 if err!=nil||!os.SameFile(src,dst){t.Fatal("payload copied rather than linked",err)}
 // Receiver settlement may precede producer unlink. The origin fence must
 // keep the receipt until both replayable source names are retired.
 p,err:=OpenPool(filepath.Join(filepath.Dir(c.Root),"pool"),1<<20);if err!=nil{t.Fatal(err)};defer p.Close()
 if n,err:=s.Handoff(p,1);err!=nil||n!=1{t.Fatal(n,err)}
 q,err:=p.Pending();if err!=nil||len(q)!=1{t.Fatal(q,err)}
 if err=p.Settle(q[0],successReceipt(q[0]));err!=nil{t.Fatal(err)}
 if n,err:=p.CompactReceipts(s,1);err!=nil||n!=0{t.Fatal("premature receipt reclamation",n,err)}
 if err=w.lock.Close();err!=nil{t.Fatal(err)}
 w,err=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
 if w.id!=id||!w.sealed||!w.linkedFormat{t.Fatal(w.Stats())}
 if err=w.Maintain(time.Now());err!=nil{t.Fatal(err)}
 if n,err:=s.Handoff(p,1);err!=nil||n!=1{t.Fatal(n,err)}
 if q,err=p.Pending();err!=nil||len(q)!=0{t.Fatal(q,err)}
 if n,err:=p.CompactReceipts(s,1);err!=nil||n!=1{t.Fatal(n,err)}
 if err=w.Close();err!=nil{t.Fatal(err)}
}
func TestLinkedActiveRecoveryRepairsOnlyUnpublishedHeader(t *testing.T){
 c,s:=activeFixture(t,1<<20);c.ManagedReceipts=true;c.LinkReleases=true
 w,err:=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
 if _,err=w.Write([]byte("{}\n"));err!=nil{t.Fatal(err)}
 id:=w.id
 // An interrupted header write in active2 is recoverable, since that
 // suffix cannot have been published. The payload must remain exact.
 if _,err=w.file.WriteAt([]byte("partial"),0);err!=nil{t.Fatal(err)}
 if err=w.file.Sync();err!=nil{t.Fatal(err)}
 w.file.Close();w.lock.Close()
 w,err=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
 if !w.sealed||w.id!=id{t.Fatal(w.Stats())}
 if err=w.Maintain(time.Now());err!=nil{t.Fatal(err)}
 keys,_,err:=s.keysAndUsed();if err!=nil||len(keys)!=1{t.Fatal(keys,err)}
 facts,b,err:=s.load(keys[0]);if err!=nil||facts.BatchID!=id||!bytes.Equal(b,[]byte("{}\n")){t.Fatal(facts,err)}
 if err=w.Close();err!=nil{t.Fatal(err)}
}
func TestLinkedReleaseCapacityAndCorruptSeal(t *testing.T){
 c,s:=activeFixture(t,1<<20);c.ManagedReceipts=true;c.LinkReleases=true;c.MaxRecords=1
 w,err:=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
 if _,err=w.Write([]byte("{}\n"));err!=nil{t.Fatal(err)}
 s.limit=linkedPrefixBytes
 if err=w.Maintain(time.Now());!errors.Is(err,ErrSpoolCapacity){t.Fatal(err)}
 path:=w.path
 if _,err=os.Stat(path);err!=nil{t.Fatal("capacity removed source",err)}
 if err=w.Close();!errors.Is(err,ErrSpoolCapacity){t.Fatal(err)}
 f,err:=os.OpenFile(path,os.O_WRONLY,0);if err!=nil{t.Fatal(err)}
 if _,err=f.WriteAt([]byte{0},0);err!=nil{t.Fatal(err)}
 // Change a nonzero header byte (the first length byte is already zero).
 if _,err=f.WriteAt([]byte{'X'},4);err!=nil{t.Fatal(err)}
 f.Close()
 if _,err=OpenActiveWriter(c,s);err==nil{t.Fatal("corrupt sealed header accepted")}
 if _,err=os.Stat(path);err!=nil{t.Fatal("corrupt source removed",err)}
}
func TestLinkedModeReadsLegacySealedSource(t *testing.T){
 c,s:=activeFixture(t,1<<20);c.ManagedReceipts=true
 w,err:=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
 if _,err=w.Write([]byte("{}\n"));err!=nil{t.Fatal(err)}
 id:=w.id
 if err=w.sealLocked();err!=nil{t.Fatal(err)}
 w.lock.Close()
 c.LinkReleases=true
 w,err=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
 if w.id!=id||w.linkedFormat{t.Fatal("legacy source misinterpreted")}
 if err=w.Maintain(time.Now());err!=nil{t.Fatal(err)}
 if _,err=w.Write([]byte("{}\n"));err!=nil{t.Fatal(err)}
 if !w.linkedFormat{t.Fatal("new format not selected")}
 if err=w.Close();err!=nil{t.Fatal(err)}
}

func TestLinkedStreamRejectsReplacementAfterProof(t *testing.T){
 c,s:=activeFixture(t,1<<20);c.ManagedReceipts=true;c.LinkReleases=true
 w,err:=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
 if _,err=w.Write([]byte("{\"x\":1}\n"));err!=nil{t.Fatal(err)}
 if err=w.sealLocked();err!=nil{t.Fatal(err)}
 facts,proof,err:=w.readActiveFacts();if err!=nil{t.Fatal(err)}
 original,err:=os.ReadFile(w.path);if err!=nil{t.Fatal(err)}
 if err=os.Rename(w.path,w.path+".old");err!=nil{t.Fatal(err)}
 if err=os.WriteFile(w.path,original,0600);err!=nil{t.Fatal(err)}
 if err=s.publishLinkedRelease(w.path,facts,proof,&w.releaseAdmission);!errors.Is(err,ErrConflict){t.Fatal("replacement accepted",err)}
 if err=os.Remove(w.path);err!=nil{t.Fatal(err)}
 if err=os.Rename(w.path+".old",w.path);err!=nil{t.Fatal(err)}
 if err=w.Close();err!=nil{t.Fatal(err)}
}
func TestLinkedStreamIndependentReplayExactBytes(t *testing.T){
 c,s:=activeFixture(t,1<<20);c.ManagedReceipts=true;c.LinkReleases=true
 w,err:=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
 if _,err=w.Write([]byte("{\"x\":1}\n"));err!=nil{t.Fatal(err)}
 if err=w.sealLocked();err!=nil{t.Fatal(err)}
 facts,proof,err:=w.readActiveFacts();if err!=nil{t.Fatal(err)}
 key:=s.path(batchKey(facts.descriptor()))
 original,err:=os.ReadFile(w.path);if err!=nil{t.Fatal(err)}
 altered:=append([]byte(nil),original...);altered[len(altered)-3]='2'
 if err=os.WriteFile(key,altered,0600);err!=nil{t.Fatal(err)}
 if err=s.publishLinkedRelease(w.path,facts,proof,&w.releaseAdmission);!errors.Is(err,ErrConflict){t.Fatal("changed copy accepted",err)}
 if err=os.WriteFile(key,original,0600);err!=nil{t.Fatal(err)}
 if err=s.publishLinkedRelease(w.path,facts,proof,&w.releaseAdmission);err!=nil{t.Fatal("exact copy rejected",err)}
 if err=w.Close();err!=nil{t.Fatal(err)}
}

func TestManagedLiveSealDefersPayloadProofToSender(t *testing.T){
 for _,corrupt:=range []bool{false,true}{t.Run(map[bool]string{false:"exact",true:"corrupt"}[corrupt],func(t *testing.T){
  c,s:=activeFixture(t,1<<20)
  c.ManagedReceipts=true;c.LinkReleases=true;c.RecordTimeOnly=true;c.MaxBytes=1024;c.MaxRecords=1
  w,err:=OpenActiveWriter(c,s);if err!=nil{t.Fatal(err)}
  raw:=[]byte("{\"x\":1}\n")
  if _,err=w.Write(raw);err!=nil{t.Fatal(err)}
  if corrupt{
   // Same-size valid JSON changed before seal: accepted-input digest must
   // stay unchanged, and independent sender must retain the failed source.
   if _,err=w.file.WriteAt([]byte("2"),linkedPrefixBytes+5);err!=nil{t.Fatal(err)}
  }
  if err=w.sealLocked();err!=nil{t.Fatal(err)}
  if w.liveSealInfo==nil||w.liveSeal.PayloadSHA256!=digest(raw){t.Fatal("missing accepted-input seal")}
  path:=w.path
  if err=w.Maintain(time.Now());err!=nil{t.Fatal(err)}
  if _,err=os.Stat(path);!errors.Is(err,os.ErrNotExist){t.Fatal("active name not retired",err)}
  keys,_,err:=s.keysAndUsed();if err!=nil||len(keys)!=1{t.Fatal(keys,err)}
  root:=filepath.Join(filepath.Dir(c.Root),"containers");if err=os.Mkdir(root,0700);err!=nil{t.Fatal(err)}
  p:=&testContainerPublication{root:root}
  n,err:=s.HandoffContainer(context.Background(),root,8<<20,1,p)
  if corrupt{
   if err==nil||n!=0||len(p.containers)!=0{t.Fatal("corruption accepted",n,err)}
   if _,err=os.Stat(s.path(keys[0]));err!=nil{t.Fatal("corrupt source lost",err)}
  }else if err!=nil||n!=1||len(p.containers)!=1{t.Fatal("exact source rejected",n,err)}
  if err=w.Close();err!=nil{t.Fatal(err)}
 })}
}
