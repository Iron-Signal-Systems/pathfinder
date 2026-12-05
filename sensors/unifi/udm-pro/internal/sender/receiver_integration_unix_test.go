//go:build linux || freebsd || darwin

package sender

import(
 "bytes"
 "context"
 "crypto/tls"
 "crypto/x509"
 "errors"
 "fmt"
 "os"
 "path/filepath"
 "testing"
 "time"
 "github.com/Iron-Signal-Systems/pathfinder/wire/bulk"
 "github.com/Iron-Signal-Systems/pathfinder/wire/observation"
 "github.com/Iron-Signal-Systems/pathfinder/wire/observationv6"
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
 version:="5"
 if os.Getenv("PATHFINDER_TEST_OBSERVATION_PROFILE")=="6"{version=ManagedObservationVersion}
 lane,err:=OpenReleaseSpool(filepath.Join(root,"release"),"sensor-a","observations",version,1<<20);if err!=nil{t.Fatal(err)}
 w,err:=OpenActiveWriter(ActiveConfig{Root:filepath.Join(root,"active"),MaxBytes:1<<20,MaxRecords:100,RolloverInterval:time.Minute,SyncInterval:time.Second,ManagedReceipts:true,LinkReleases:version=="6"},lane);if err!=nil{t.Fatal(err)}
 row:=[]byte(`{"observed_at":"2026-11-20T10:45:25Z","schema_version":"5","sensor_id":"sensor-a","observed":{},"context":{},"enrichment":{}}`+"\n")
 // The managed profile exercises real typed encoding and serial hard-link
 // publication, not a synthetic V6 JSON envelope.
 rows:=make([][]byte,100)
 for i:=range rows{
  rows[i]=row
  if version=="6"{
   o:=observation.New();o.SensorID="sensor-a";o.ObservedAt=time.Unix(1796390400,int64(i)+123456789).UTC()
   o.Observed.Network.Protocol="tcp";o.Observed.Network.SourceIP="192.0.2.10";o.Observed.Transport.DestinationPort=443
   o.Observed.DNS.Questions=[]observation.DNSQuestion{{Name:"example.org",Type:"A"}}
   raw,e:=observationv6.Encode(o);if e!=nil{t.Fatal(e)}
   rows[i]=append(raw,'\n')
  }
  if _,err=w.Write(rows[i]);err!=nil{t.Fatal(err)}
 }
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
 other,b,err:=Seal(d.SensorID,d.Stream,d.SchemaVersion,d.BatchID,bytes.Join(rows[:99],nil));if err!=nil{t.Fatal(err)}
 if _,err=c.Deliver(context.Background(),other,b);!errors.Is(err,ErrConflict){t.Fatal("conflict not rejected",err)}
 // An authenticated receiver receipt must also match the original staged
 // bytes locally before we can reclaim them.
 if err=p.Settle(d,receipt);err!=nil{t.Fatal(err)}
 if n,err:=p.CompactReceipts(lane,1);err!=nil||n!=1{t.Fatal("receipt reclamation",n,err)}
 if q,err=p.Pending();err!=nil||len(q)!=0{t.Fatal(q,err)}
 t.Logf("ACTUAL_RECEIVER_INTEGRATION_PASS version=%s gzip=true lost_ack_replay=true conflict_rejected=true settled=true",version)
}


// Separate actual process; same bulk client and grouped settlement used by
// Gateway. The backend deliberately loses the first complete response.
func TestActualReceiverBulkIntegration(t *testing.T){
 endpoint:=os.Getenv("PATHFINDER_TEST_RECEIVER")
 if endpoint==""{t.Skip("isolated backend integration harness only")}
 pair,err:=tls.LoadX509KeyPair(os.Getenv("PATHFINDER_TEST_CERT"),os.Getenv("PATHFINDER_TEST_KEY"));if err!=nil{t.Fatal(err)}
 ca,err:=os.ReadFile(os.Getenv("PATHFINDER_TEST_CA"));if err!=nil{t.Fatal(err)}
 roots:=x509.NewCertPool();if !roots.AppendCertsFromPEM(ca){t.Fatal("test CA")}
 c,err:=NewClient(endpoint+BatchPath,"127.0.0.1",roots,pair,15*time.Second);if err!=nil{t.Fatal(err)}
 defer c.CloseIdleConnections()
 root:=filepath.Join(t.TempDir(),"pool")
 p,err:=OpenBulkPoolWithBudget(root,32<<20,nil,"sensor-a");if err!=nil{t.Fatal(err)}
 defer func(){if p!=nil{p.Close()}}()
 for i:=0;i<65;i++{
  var raw bytes.Buffer
  for j:=0;j<100;j++{
   o:=observation.New();o.SensorID="sensor-a";o.ObservedAt=time.Unix(1796390400,int64(i*100+j)+123456789).UTC()
   o.Observed.Network.Protocol="tcp";o.Observed.Network.SourceIP="192.0.2.10";o.Observed.Transport.DestinationPort=443
   row,e:=observationv6.Encode(o);if e!=nil{t.Fatal(e)}
   raw.Write(row);raw.WriteByte('\n')
  }
  d,b,e:=Seal("sensor-a","observations","6",fmt.Sprintf("bulk-observation-%03d",i),raw.Bytes());if e!=nil{t.Fatal(e)}
  if _,e=p.Stage(d,b);e!=nil{t.Fatal(e)}
 }
 headers,err:=p.pendingHeaders();if err!=nil{t.Fatal(err)}
 plan,err:=selectBulkPlan(headers,bulk.MaxWireBytes);if err!=nil||len(plan.Manifest.Members)!=65{t.Fatal(plan.ID,err)}
 // Publish one actual durable container, then use exactly that file
 // for the original request and the replay after reopening the pool.
 containers:=filepath.Join(filepath.Dir(root),"containers")
 if err=os.Mkdir(containers,0700);err!=nil{t.Fatal(err)}
 container,err:=PublishDurableContainer(containers,bulk.MaxWireBytes,nil,plan.Manifest,p.openBulkMember);if err!=nil{t.Fatal(err)}
 // ACK loss must leave every original local artifact intact.
 if _,err=c.DeliverBulkBody(context.Background(),plan,container.Open);err==nil{t.Fatal("lost bulk ACK accepted")}
 pending,err:=p.Pending();if err!=nil||len(pending)!=65{t.Fatal(len(pending),err)}
 if err=p.Close();err!=nil{t.Fatal(err)}
 p=nil
 c.CloseIdleConnections()
 p,err=OpenBulkPoolWithBudget(root,32<<20,nil,"sensor-a");if err!=nil{t.Fatal(err)}
 headers,err=p.pendingHeaders();if err!=nil{t.Fatal(err)}
 replay,err:=selectBulkPlan(headers,bulk.MaxWireBytes);if err!=nil||replay.ID!=plan.ID{t.Fatal("reopen changed roster",err)}
 container,err=OpenDurableContainer(container.Path,bulk.MaxWireBytes);if err!=nil{t.Fatal(err)}
 response,err:=c.DeliverBulkBody(context.Background(),replay,container.Open)
 if err!=nil{t.Fatal(err)}
 for _,r:=range response.Receipts{if !r.AlreadyPreserved{t.Fatal("expected duplicate receipt",r)}}
 // Malformed aggregate receipt must not settle any member.
 bad:=response
 bad.Receipts=append([]bulk.Receipt(nil),response.Receipts...)
 bad.Receipts[0].RecordCount++
 if bulk.ValidateResponse(replay,bad)==nil{t.Fatal("bad receipt accepted")}
 for i:=0;i<len(replay.Manifest.Members);i+=64{
  end:=min(i+64,len(replay.Manifest.Members))
  var ds []Descriptor;var rs []Receipt
  for j:=i;j<end;j++{ds=append(ds,Descriptor(replay.Manifest.Members[j]));rs=append(rs,Receipt(response.Receipts[j]))}
  if err=p.settleGroup(ds,rs);err!=nil{t.Fatal(err)}
 }
 pending,err=p.Pending();if err!=nil||len(pending)!=0{t.Fatal(len(pending),err)}
 if err=p.Close();err!=nil{t.Fatal(err)}
 p=nil
 p,err=OpenBulkPoolWithBudget(root,32<<20,nil,"sensor-a");if err!=nil{t.Fatal(err)}
 pending,err=p.Pending();if err!=nil||len(pending)!=0{t.Fatal("settlement not durable",len(pending),err)}
 t.Log("ACTUAL_BULK_RECEIVER_PASS members=65 records=6500 lost_ack_replay=true grouped_settlement=true reopen=true durable_container=true")
}
