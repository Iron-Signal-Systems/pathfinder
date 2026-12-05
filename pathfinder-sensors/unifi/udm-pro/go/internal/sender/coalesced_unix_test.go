//go:build linux || freebsd || darwin

package sender

import (
 "bytes"
 "context"
 "errors"
 "os"
 "path/filepath"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/decode"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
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

func TestCoalescedNativeMatchesIndividualEncoding(t *testing.T){
 root,err:=filepath.EvalSymlinks(t.TempDir());if err!=nil{t.Fatal(err)}
 spool,err:=OpenReleaseSpool(filepath.Join(root,"release"),"Gateway","observations",v6.Version,4<<20);if err!=nil{t.Fatal(err)}
 c:=ActiveConfig{Root:filepath.Join(root,"active"),MaxBytes:1<<20,MaxRecords:13,RolloverInterval:time.Minute,SyncInterval:15*time.Second,ManagedReceipts:true,LinkReleases:true,RecordTimeOnly:true}
 w,err:=OpenActiveWriter(c,spool);if err!=nil{t.Fatal(err)}
 store,err:=NewProducerStore(w);if err!=nil{t.Fatal(err)}
 var records [NativeWriteGroupRecords]v6.Record
 var times [NativeWriteGroupRecords]time.Time
 want:=map[string]bool{}
 var chunk []byte
 for i:=range records{
  // Distinct real Ethernet/IPv4/UDP frame headers. Each record is
  // decoded independently for the single-record encoding oracle.
  frame:=make([]byte,42);frame[12]=8;frame[14]=0x45;frame[16]=0;frame[17]=28;frame[22]=64;frame[23]=17
  copy(frame[26:30],[]byte{192,0,2,byte(i+1)});copy(frame[30:34],[]byte{198,51,100,2})
  frame[34]=0xc0;frame[35]=byte(i);frame[36]=1;frame[37]=0xbb;frame[39]=8
  native:=func()v6.Record{
   r,ok:=decode.FrameV6(frame);if !ok{t.Fatal("native decode")}
   o:=observation.New();r.Context=o.Context;r.SensorID="Gateway";r.Interface="br0";r.InterfaceIndex=1;r.TimestampSource=o.TimestampSource
   return r
  }
  times[i]=time.Unix(1796390400,int64(i+1)).UTC()
  records[i]=native();oracle:=native()
  data,e:=v6.AppendNative(nil,&oracle,times[i]);if e!=nil{t.Fatal(e)}
  chunk=append(chunk,data...);chunk=append(chunk,'\n')
  if (i+1)%c.MaxRecords==0||i==len(records)-1{want[string(chunk)]=true;chunk=chunk[:0]}
 }
 _,n,d,err:=store.WriteNativeObservations(records[:],times[:],nil,4096)
 if err!=nil||n!=len(records)||d!=0{t.Fatal(n,d,err)}
 if st:=w.Stats();st.Written!=uint64(len(records))||st.PayloadWrites>=uint64(len(records)){t.Fatal(st)}
 if err=w.Close();err!=nil{t.Fatal(err)}
 keys,_,err:=spool.keysAndUsed();if err!=nil||len(keys)!=len(want){t.Fatal(keys,err)}
 for _,key:=range keys{
  _,data,e:=spool.load(key);if e!=nil||!want[string(data)]{t.Fatal("grouped bytes/order differ from native single-record encoding",e)}
  delete(want,string(data))
 }
 if len(want)!=0{t.Fatal("missing exact original batches",len(want))}
}
