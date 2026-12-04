//go:build linux || freebsd || darwin

package sender

import(
 "bytes"
 "context"
 "crypto/tls"
 "crypto/x509"
 "errors"
 "os"
 "path/filepath"
 "testing"
 "time"
)

// This test is invoked by the backend's integration test in an isolated
// process. Normal sensor unit tests do not connect to any receiver.
func TestActualReceiverIntegration(t *testing.T){
 endpoint:=os.Getenv("PATHFINDER_TEST_RECEIVER")
 if endpoint==""{t.Skip("isolated backend integration harness only")}
 pair,err:=tls.LoadX509KeyPair(os.Getenv("PATHFINDER_TEST_CERT"),os.Getenv("PATHFINDER_TEST_KEY"));if err!=nil{t.Fatal(err)}
 ca,err:=os.ReadFile(os.Getenv("PATHFINDER_TEST_CA"));if err!=nil{t.Fatal(err)}
 roots:=x509.NewCertPool();if !roots.AppendCertsFromPEM(ca){t.Fatal("test CA")}
 c,err:=NewClient(endpoint+BatchPath,"127.0.0.1",roots,pair,5*time.Second);if err!=nil{t.Fatal(err)}
 defer c.CloseIdleConnections()
 root,err:=filepath.EvalSymlinks(t.TempDir());if err!=nil{t.Fatal(err)}
 lane,err:=OpenReleaseSpool(filepath.Join(root,"release"),"sensor-a","observations","5",1<<20);if err!=nil{t.Fatal(err)}
 w,err:=OpenActiveWriter(ActiveConfig{Root:filepath.Join(root,"active"),MaxBytes:1<<20,MaxRecords:100,RolloverInterval:time.Minute,SyncInterval:time.Second,ManagedReceipts:true},lane);if err!=nil{t.Fatal(err)}
 row:=[]byte(`{"observed_at":"2026-11-20T10:45:25Z","schema_version":"5","sensor_id":"sensor-a","observed":{},"context":{},"enrichment":{}}`+"\n")
 for i:=0;i<100;i++{if _,err=w.Write(row);err!=nil{t.Fatal(err)}}
 if err=w.Close();err!=nil{t.Fatal(err)}
 poolRoot:=filepath.Join(root,"pool")
 p,err:=OpenPool(poolRoot,1<<20);if err!=nil{t.Fatal(err)}
 if n,err:=lane.Handoff(p,1);err!=nil||n!=1{t.Fatal(n,err)}
 q,err:=p.Pending();if err!=nil||len(q)!=1{t.Fatal(q,err)}
 d:=q[0]
 encoded,err:=p.Load(d);if err!=nil{t.Fatal(err)}
 if d.Encoding!="gzip"||d.RecordCount!=100{t.Fatal(d)}
 // Receiver deliberately discards the first response AFTER durable READY.
 if _,err=c.Deliver(context.Background(),d,encoded);err==nil{t.Fatal("lost ACK accepted")}
 if _,err=p.Load(d);err!=nil{t.Fatal("missing pending source after lost ACK",err)}
 if err=p.Close();err!=nil{t.Fatal(err)}
 c.CloseIdleConnections()
 p,err=OpenPool(poolRoot,1<<20);if err!=nil{t.Fatal(err)}
 defer p.Close()
 replay,err:=p.Load(d);if err!=nil||!bytes.Equal(encoded,replay){t.Fatal("reopened encoded bytes differ",err)}
 receipt,err:=c.Deliver(context.Background(),d,replay)
 if err!=nil||!receipt.AlreadyPreserved{t.Fatal("receiver replay failed",receipt,err)}
 // Same identity with changed source is a conflict, not settlement.
 other,b,err:=Seal(d.SensorID,d.Stream,d.SchemaVersion,d.BatchID,bytes.Repeat(row,99));if err!=nil{t.Fatal(err)}
 if _,err=c.Deliver(context.Background(),other,b);!errors.Is(err,ErrConflict){t.Fatal("conflict not rejected",err)}
 // An authenticated receiver receipt must also match the original staged
 // bytes locally before we can reclaim them.
 if err=p.Settle(d,receipt);err!=nil{t.Fatal(err)}
 if n,err:=p.CompactReceipts(lane,1);err!=nil||n!=1{t.Fatal("receipt reclamation",n,err)}
 if q,err=p.Pending();err!=nil||len(q)!=0{t.Fatal(q,err)}
 t.Log("ACTUAL_RECEIVER_INTEGRATION_PASS gzip=true lost_ack_replay=true conflict_rejected=true settled=true")
}
