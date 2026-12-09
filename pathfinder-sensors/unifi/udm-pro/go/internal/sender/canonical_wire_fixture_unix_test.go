//go:build linux || freebsd || darwin
package sender
import(
 "context"
 "io"
 "os"
 "path/filepath"
 "testing"
 "time"
)
func TestCanonicalWirelessContainerFixture(t *testing.T){
 root,e:=filepath.EvalSymlinks(t.TempDir());if e!=nil{t.Fatal(e)}
 poolRoot:=filepath.Join(root,"pool")
 pool,e:=OpenVersionedContainerPool(poolRoot,32<<20,8<<20,nil,"pi-zero2",CandidateObservationVersion,true);if e!=nil{t.Fatal(e)}
 defer func(){if e:=pool.Close();e!=nil{t.Error(e)}}()
 for _,stream:=range []string{"wifi","bluetooth_classic","bluetooth_le"}{
  spool,e:=OpenReleaseSpool(filepath.Join(root,"release",stream),"pi-zero2",stream,"1",8<<20);if e!=nil{t.Fatal(e)}
  cfg:=ActiveConfig{Root:filepath.Join(root,"active",stream),MaxBytes:1<<20,MaxRecords:2,RolloverInterval:time.Minute,SyncInterval:time.Second,ManagedReceipts:true,LinkReleases:true,RecordTimeOnly:true}
  writer,e:=OpenActiveWriter(cfg,spool);if e!=nil{t.Fatal(e)}
  store,e:=NewProducerStore(writer);if e!=nil{t.Fatal(e)}
  switch stream{
  case "wifi":v:=canonicalWiFi();v.Kind="cache_read";v.CaptureMethod="cached_report";v.TimestampSource="api_report";bssid:="02:00:00:00:00:01";v.Facts.BSSID=&bssid;e=store.WriteCanonicalWiFi(v)
  case "bluetooth_classic":e=store.WriteCanonicalClassic(canonicalClassic())
  case "bluetooth_le":e=store.WriteCanonicalLE(canonicalLE())
  }
  if e!=nil{t.Fatal(e)}
  if e=store.Close();e!=nil{t.Fatal(e)}
  moved,e:=spool.HandoffContainer(context.Background(),poolRoot,8<<20,4,pool);if e!=nil||moved!=1{t.Fatal(stream,moved,e)}
 }
 pending,e:=pool.PendingContainers();if e!=nil||len(pending)!=3{t.Fatal(pending,e)}
 dir:=os.Getenv("PATHFINDER_CANONICAL_FIXTURE_DIR")
 for _,c:=range pending{
  if len(c.Plan.Manifest.Members)!=1{t.Fatal(c.Plan)}
  d:=c.Plan.Manifest.Members[0]
  if d.RecordCount!=1||d.SchemaVersion!="1"{t.Fatal(d)}
  if dir==""{continue}
  file,e:=os.OpenFile(filepath.Join(dir,d.Stream+".wire"),os.O_WRONLY|os.O_CREATE|os.O_EXCL,0600);if e!=nil{t.Fatal(e)}
  reader,e:=c.Open();if e!=nil{file.Close();t.Fatal(e)}
  n,e:=io.Copy(file,reader);reader.Close();closeErr:=file.Close()
  if e!=nil||closeErr!=nil||n!=c.Plan.WireBytes{t.Fatal(n,e,closeErr)}
 }
}
