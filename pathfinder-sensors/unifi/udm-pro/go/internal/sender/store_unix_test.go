//go:build linux || freebsd || darwin

package sender
import(
 "testing"
 "time"
)
func TestProducerStoreUsesManagedCustody(t *testing.T){
 c,lane:=activeFixture(t,1<<20);c.ManagedReceipts=true;c.MaxRecords=1
 w,err:=OpenActiveWriter(c,lane);if err!=nil{t.Fatal(err)}
 s,err:=NewProducerStore(w);if err!=nil{t.Fatal(err)}
 if _,err=s.Write([]byte("{}\n"));err!=nil{t.Fatal(err)}
 if got:=s.Stats();got.ActiveBytes!=3||got.CompressionMode!="managed_release"{t.Fatal(got)}
 if err=w.Maintain(time.Now());err!=nil{t.Fatal(err)}
 if got:=s.Stats();got.ActiveBytes!=0||got.CompletedSegments!=1||got.CompletedBytes<=3||got.RetentionDeletes!=0{t.Fatal(got)}
 if err=s.Close();err!=nil{t.Fatal(err)}
}
