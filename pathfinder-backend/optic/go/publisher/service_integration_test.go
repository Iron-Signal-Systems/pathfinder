package publisher

import(
 "bytes"
 "context"
 "crypto/ed25519"
 "encoding/json"
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/projection"
)
func TestPublisherSocketIntegration(t *testing.T){
 dir:=os.Getenv("OPTIC_TEST_PUBLISHER_SOCKET");if dir==""{t.Skip("requires disposable publisher PostgreSQL socket")}
 c,e:=DecodeServiceConfig(strings.NewReader(serviceFixture));if e!=nil{t.Fatal(e)}
 c.SocketDir=dir;c.Database="pathfinder_publisher_ci"
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 db,e:=c.ConnectService(ctx);if e!=nil{t.Fatal(e)};defer db.Close()
 if db.Stats().MaxOpenConnections!=1{t.Fatal("connection ceiling")}
 for _,q:=range []string{"SELECT private_value FROM pathfinder.sensor","SELECT private_value FROM pathfinder.sensor_observation","SELECT * FROM pathfinder.secret","UPDATE pathfinder.sensor SET sensor_key='changed'","INSERT INTO pathfinder.secret VALUES('bad')"}{
  if _,e=db.ExecContext(ctx,q);e==nil{t.Fatal("excess authority",q)}
 }
 key:=ed25519.NewKeyFromSeed(bytes.Repeat([]byte{3},32))
 exporter:=Exporter{DB:db,DatabaseName:c.Database,Role:LoginName,Key:key}
 root:=filepath.Join(t.TempDir(),"retired");if e=os.Mkdir(root,0750);e!=nil{t.Fatal(e)}
 binding:=projection.Binding{Authority:c.Authority,Scope:c.Scope,Epoch:c.Epoch,PublicKey:key.Public().(ed25519.PublicKey)}
 q:=Request{Authority:c.Authority,Scope:c.Scope,Epoch:c.Epoch,Sequence:1,PreviousSHA256:projection.InitialCursor().SHA256,FirstOrdinal:1,MaxRecords:1}
 for _,schema:=range []string{"6","7"}{
  receipt:=RetiredReceipt{Format:"pathfinder-receiver-ready-v1",SensorID:"sensor-ci",Stream:"observations",BatchID:"wire-"+schema,SchemaVersion:schema,SHA256:strings.Repeat("a",64),RecordCount:2,PayloadBytes:100,PreservedAt:time.Date(2026,12,6,12,0,0,map[string]int{"6":84956207,"7":84956707}[schema],time.UTC)}
  k:=keyFor(receipt);raw,e:=json.Marshal(receipt);if e!=nil{t.Fatal(e)}
  path:=filepath.Join(root,k+".receipt.json");if e=os.WriteFile(path,raw,0440);e!=nil{t.Fatal(e)}
  proof,e:=ReadRetired(root,k);if e!=nil{t.Fatal(e)}
  data,e:=exporter.Window(ctx,proof,q);if e!=nil{t.Fatal(schema,e)}
  v,e:=projection.Verify(data,binding);if e!=nil||v.Window.BatchRecords!=2||len(v.Window.Records)!=1||v.Window.Records[0].Ordinal!=1||v.Window.Records[0].DNSQuery==nil||*v.Window.Records[0].DNSQuery!="example.org"{t.Fatal(v,e)}
  next:=q;next.FirstOrdinal=2;next.Sequence=2;next.PreviousSHA256=v.SHA256
  data,e=exporter.Window(ctx,proof,next);if e!=nil{t.Fatal(e)}
  v,e=projection.Verify(data,binding);if e!=nil||len(v.Window.Records)!=1||v.Window.Records[0].Ordinal!=2||v.Window.Records[0].SourceIP!=nil{t.Fatal("null coverage",v,e)}
  // Mismatched schema or digest must never authorize export.
  bad:=proof;bad.receipt.SchemaVersion=map[string]string{"6":"7","7":"6"}[schema]
  if _,e=exporter.Window(ctx,bad,q);e==nil{t.Fatal("wrong schema accepted")}
  bad=proof;bad.receipt.SHA256=strings.Repeat("b",64)
  if _,e=exporter.Window(ctx,bad,q);e==nil{t.Fatal("wrong digest accepted")}
  bad=proof;bad.receipt.PreservedAt=bad.receipt.PreservedAt.Add(time.Microsecond)
  if _,e=exporter.Window(ctx,bad,q);e==nil{t.Fatal("adjacent stored microsecond accepted")}
  bad=proof;bad.receipt.RecordCount++
  if _,e=exporter.Window(ctx,bad,q);e==nil{t.Fatal("wrong record count accepted")}
  bad=proof;bad.receipt.PayloadBytes++
  if _,e=exporter.Window(ctx,bad,q);e==nil{t.Fatal("wrong payload size accepted")}
 }
}
