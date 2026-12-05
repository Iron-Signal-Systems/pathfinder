//go:build linux || freebsd || darwin

package sender
import("testing";"time";"bytes";"io")
func TestManagedRecordTimePolicyAboveLegacyCount(t *testing.T){
 c,s:=activeFixture(t,64<<20);c.ManagedReceipts=true;c.LinkReleases=true;c.RecordTimeOnly=true;c.MaxBytes=16<<20;c.MaxRecords=25001;c.RolloverInterval=300*time.Second
 w,e:=OpenActiveWriter(c,s);if e!=nil{t.Fatal(e)}
 raw:=[]byte("{}\n")
 for i:=0;i<c.MaxRecords;i++{if _,e=w.Write(raw);e!=nil{t.Fatal(i,e)}}
 if st:=w.Stats();st.Records!=c.MaxRecords||st.Released!=0{t.Fatal(st)}
 if e=w.Maintain(time.Now());e!=nil{t.Fatal(e)}
 if _,e=w.Write(raw);e!=nil{t.Fatal(e)}
 if e=w.Maintain(time.Now().Add(c.RolloverInterval));e!=nil{t.Fatal(e)}
 if e=w.Close();e!=nil{t.Fatal(e)}
 keys,_,e:=s.keysAndUsed();if e!=nil||len(keys)!=2{t.Fatal(keys,e)}
 counts:=map[int]bool{}
 for _,key:=range keys{
  f,r,offset,_,e:=s.openReleaseStream(key);if e!=nil{t.Fatal(e)}
  e=proveReleaseStream(r,io.NewSectionReader(f,offset,int64(r.PayloadBytes)),nil);f.Close();if e!=nil{t.Fatal(e)}
  counts[r.RecordCount]=true
 }
 if !counts[c.MaxRecords]||!counts[1]{t.Fatal(counts)}
}
func TestManagedSafetyCapRetainsEvidence(t *testing.T){
 c,s:=activeFixture(t,1<<20);c.ManagedReceipts=true;c.LinkReleases=true;c.RecordTimeOnly=true;c.MaxBytes=6;c.MaxRecords=1000000
 w,e:=OpenActiveWriter(c,s);if e!=nil{t.Fatal(e)}
 raw:=[]byte("{}\n")
 for i:=0;i<2;i++{if _,e=w.Write(raw);e!=nil{t.Fatal(e)}}
 if e=w.Maintain(time.Now());e!=nil{t.Fatal(e)}
 if st:=w.Stats();st.Records!=2||st.Released!=0{t.Fatal("routine byte rollover",st)}
 if _,e=w.Write(raw);e!=nil{t.Fatal(e)}
 if e=w.Close();e!=nil{t.Fatal(e)}
 keys,_,e:=s.keysAndUsed();if e!=nil||len(keys)!=2{t.Fatal(keys,e)}
 for _,key:=range keys{r,p,e:=s.load(key);if e!=nil||!bytes.Equal(p,bytes.Repeat(raw,r.RecordCount)){t.Fatal(r,e)}}
}
