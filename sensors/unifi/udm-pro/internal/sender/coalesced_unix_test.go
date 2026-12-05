//go:build linux || freebsd || darwin

package sender

import (
 "bytes"
 "context"
 "errors"
 "os"
 "testing"
 "time"
)

func TestCoalescedRunPreservesCountAndBytesAtRollover(t *testing.T){
 c,spool:=activeFixture(t,1<<20)
 c.ManagedReceipts=true;c.LinkReleases=true;c.RecordTimeOnly=true;c.MaxBytes=1024;c.MaxRecords=3
 w,err:=OpenActiveWriter(c,spool);if err!=nil{t.Fatal(err)}
 store,err:=NewProducerStore(w);if err!=nil{t.Fatal(err)}
 raw:=[]byte("{}\n");data:=bytes.Repeat(raw,8)
 n,d,err:=store.writePreparedRuns(data,[]int{3,6,9,12,15,18,21,24})
 if err!=nil||n!=8||d!=0{t.Fatal(n,d,err)}
 if st:=w.Stats();st.Written!=8||st.Released!=6||st.PayloadWrites!=3{t.Fatal(st)}
 if err=w.Close();err!=nil{t.Fatal(err)}
 keys,_,err:=spool.keysAndUsed();if err!=nil||len(keys)!=3{t.Fatal(keys,err)}
 total:=0
 for _,key:=range keys{r,p,e:=spool.load(key);if e!=nil||!bytes.Equal(p,bytes.Repeat(raw,r.RecordCount)){t.Fatal(r,e)};total+=r.RecordCount}
 if total!=8{t.Fatal(total)}
}
func TestCoalescedRunByteLimitAndWriteError(t *testing.T){
 c,spool:=activeFixture(t,1<<20)
 c.ManagedReceipts=true;c.LinkReleases=true;c.RecordTimeOnly=true;c.MaxBytes=7;c.MaxRecords=64
 w,err:=OpenActiveWriter(c,spool);if err!=nil{t.Fatal(err)}
 s,_:=NewProducerStore(w)
 n,d,err:=s.writePreparedRuns([]byte("{}\n{}\n{}\n"),[]int{3,6,9})
 if n!=3||d!=0||err!=nil{t.Fatal(n,d,err)}
 if st:=w.Stats();st.PayloadWrites!=2||st.Released!=2||st.Records!=1{t.Fatal(st)}
 path:=w.path
 if err=w.file.Close();err!=nil{t.Fatal(err)}
 if n,err=w.writePreparedRun([]byte("{}\n"),[]int{3},0);n!=0||err==nil||!w.poisoned{t.Fatal(n,err)}
 if err=w.Maintain(time.Now());err==nil{t.Fatal("poisoned writer admitted")}
 if err=w.Close();err==nil{t.Fatal("poisoned close passed")}
 if _,err=os.Stat(path);err!=nil{t.Fatal(err)}
}
func TestCoalescedRunCapacityPreservesAcceptedPrefix(t *testing.T){
 c,spool:=activeFixture(t,1<<20)
 c.ManagedReceipts=true;c.LinkReleases=true;c.RecordTimeOnly=true;c.MaxBytes=1024;c.MaxRecords=1
 spool.limit=1
 w,err:=OpenActiveWriter(c,spool);if err!=nil{t.Fatal(err)}
 s,_:=NewRetryingProducerStore(w,context.Background(),time.Millisecond,time.Millisecond)
 n,d,err:=s.writePreparedRuns([]byte("{}\n{}\n{}\n"),[]int{3,6,9})
 if n!=1||d!=2||err!=nil{t.Fatal(n,d,err)}
 if st:=w.Stats();st.Written!=1||st.Records!=1||!st.Sealed{t.Fatal(st)}
 if st:=s.PressureStats();st.Expired!=2{t.Fatal(st)}
 if err=w.Close();!errors.Is(err,ErrSpoolCapacity){t.Fatal(err)}
}
