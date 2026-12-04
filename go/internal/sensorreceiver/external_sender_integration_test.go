package sensorreceiver

import(
 "bytes"
 "context"
 "crypto/tls"
 "crypto/x509"
 "crypto/x509/pkix"
 "encoding/pem"
 "encoding/json"
 "fmt"
 "math/big"
 "net"
 "net/http"
 "net/http/httptest"
 "net/url"
 "os"
 "os/exec"
 "path/filepath"
 "strconv"
 "strings"
 "sync/atomic"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/go/internal/sensoringest"
)

// Exercise the actual sensor module's compiled sender code across the
// real backend receiver handler and READY filesystem. No SQL, production
// certificates, or live receiver address is involved.
func TestExternalSenderIntegration(t *testing.T){
 binary:=os.Getenv("PATHFINDER_SENDER_TEST_BINARY")
 if binary==""{t.Skip("sensor test executable not supplied")}
 now:=time.Now()
 caT:=&x509.Certificate{SerialNumber:big.NewInt(101),Subject:pkix.Name{CommonName:"Isolated integration CA"},NotBefore:now.Add(-time.Hour),NotAfter:now.Add(time.Hour),IsCA:true,BasicConstraintsValid:true,KeyUsage:x509.KeyUsageCertSign}
 _,ca,key:=certificate(t,nil,nil,caT)
 roots:=x509.NewCertPool();roots.AddCert(ca)
 serverPair,_,_:=certificate(t,ca,key,&x509.Certificate{SerialNumber:big.NewInt(102),NotBefore:now.Add(-time.Hour),NotAfter:now.Add(time.Hour),KeyUsage:x509.KeyUsageDigitalSignature,ExtKeyUsage:[]x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},IPAddresses:[]net.IP{net.ParseIP("127.0.0.1")}})
 uri,_:=url.Parse("spiffe://pathfinder.test/sensor/sensor-a")
 _,leaf,clientKey:=certificate(t,ca,key,&x509.Certificate{SerialNumber:big.NewInt(103),NotBefore:now.Add(-time.Hour),NotAfter:now.Add(time.Hour),KeyUsage:x509.KeyUsageDigitalSignature,ExtKeyUsage:[]x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},URIs:[]*url.URL{uri}})
 root:=t.TempDir()
 write:=func(name,kind string,der []byte)string{
  p:=filepath.Join(root,name);if err:=os.WriteFile(p,pem.EncodeToMemory(&pem.Block{Type:kind,Bytes:der}),0600);err!=nil{t.Fatal(err)};return p
 }
 certPath:=write("client.pem","CERTIFICATE",leaf.Raw)
 keyDER,err:=x509.MarshalECPrivateKey(clientKey);if err!=nil{t.Fatal(err)}
 keyPath:=write("client.key","EC PRIVATE KEY",keyDER)
 caPath:=write("ca.pem","CERTIFICATE",ca.Raw)
 ready:=filepath.Join(root,"ready")
 if err=os.Mkdir(ready,0750);err!=nil{t.Fatal(err)}
 if err=os.Chmod(ready,0750);err!=nil{t.Fatal(err)}
 store,err:=sensoringest.OpenReadyCustody(ready);if err!=nil{t.Fatal(err)}
 h,err:=NewHandler(store,IdentityPolicy{uri.String():"sensor-a"});if err!=nil{t.Fatal(err)}
 var lost atomic.Bool
 var firstBatch atomic.Value
 // Run the unchanged handler through a response recorder. Only after it
 // returns 201, close the actual TLS connection without returning its ACK.
 // Later requests go to the same durable receiver custody.
 wrapped:=http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if !lost.Load(){
   rr:=httptest.NewRecorder();h.ServeHTTP(rr,r)
   if rr.Code==http.StatusCreated&&lost.CompareAndSwap(false,true){
    firstBatch.Store(r.Header.Get("X-Pathfinder-Batch-ID"))
    hj,ok:=w.(http.Hijacker);if !ok{t.Error("test transport cannot drop response");return}
    conn,_,err:=hj.Hijack();if err!=nil{t.Error(err);return}
    conn.Close();return
   }
   for k,v:=range rr.Header(){w.Header()[k]=v}
   w.WriteHeader(rr.Code);w.Write(rr.Body.Bytes());return
  }
  h.ServeHTTP(w,r)
 })
 srv:=httptest.NewUnstartedServer(wrapped)
 srv.TLS=&tls.Config{MinVersion:tls.VersionTLS13,ClientAuth:tls.RequireAndVerifyClientCert,ClientCAs:roots,Certificates:[]tls.Certificate{serverPair}}
 srv.StartTLS();defer srv.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 cmd:=exec.CommandContext(ctx,binary,"-test.run=^TestActualReceiverIntegration$","-test.v","-test.count=1")
 cmd.Env=append(os.Environ(),"PATHFINDER_TEST_RECEIVER="+srv.URL,"PATHFINDER_TEST_CERT="+certPath,"PATHFINDER_TEST_KEY="+keyPath,"PATHFINDER_TEST_CA="+caPath)
 output,err:=cmd.CombinedOutput()
 if err!=nil||!strings.Contains(string(output),"ACTUAL_RECEIVER_INTEGRATION_PASS"){t.Fatalf("sender integration: %v\n%s",err,output)}
 t.Log(string(output))
 if !lost.Load(){t.Fatal("lost acknowledgement was not exercised")}
 id,ok:=firstBatch.Load().(string);if !ok||id==""{t.Fatal("missing batch identity")}
 keyName,err:=sensoringest.ReadyKey("sensor-a",sensoringest.Observations,id);if err!=nil{t.Fatal(err)}
 receipt,raw,err:=sensoringest.ReadReady(ready,keyName)
 if err!=nil||receipt.RecordCount!=100||!bytes.Equal(raw,bytes.Repeat([]byte(observationRow),100)){t.Fatal("receiver raw evidence changed",receipt,err)}
 entries,err:=os.ReadDir(ready);if err!=nil{t.Fatal(err)}
 count:=0
 for _,e:=range entries{if strings.HasSuffix(e.Name(),".ready.json"){count++}}
 if count!=1{t.Fatal("duplicate receiver READY publication",count)}
 t.Log("EXTERNAL_SENDER_READY_PASS records=100 ready_batches=1 SQL_writes=0")
 // Separate subprocesses ensure independent writer/custody state and
 // comparable process CPU measurements. Same receiver and wire schema.
 profile:=os.Getenv("PATHFINDER_TEST_COMPARISON_PROFILE")
 scale,trials:=1,1
 switch profile{case "","screen":profile="screen";case "extended":scale,trials=8,3;default:t.Fatal("unknown profile")}
 modes:=[]string{"serial","linked","pipeline"}
 // Rotate execution order so each mode occupies each ordinal position
 // once in the extended comparison. All processes use fresh local custody.
 for trial:=0;trial<trials;trial++{
  for offset:=range modes{
   mode:=modes[(trial+offset)%len(modes)]
   runCtx,stop:=context.WithTimeout(context.Background(),60*time.Second)
   started:=time.Now()
   run:=exec.CommandContext(runCtx,binary,"-test.run=^TestActualReceiverFourLanes$","-test.v","-test.count=1")
   run.Env=append(os.Environ(),"PATHFINDER_TEST_RECEIVER="+srv.URL,"PATHFINDER_TEST_CERT="+certPath,"PATHFINDER_TEST_KEY="+keyPath,"PATHFINDER_TEST_CA="+caPath,"PATHFINDER_TEST_WRITER_MODE="+mode,"PATHFINDER_TEST_WRITER_TRIAL="+strconv.Itoa(trial),"PATHFINDER_TEST_COMPARISON_PROFILE="+profile)
   out,e:=run.CombinedOutput();stop()
   if e!=nil||!strings.Contains(string(out),"FOUR_LANE_RECEIVER_PASS mode="+mode){t.Fatalf("four-lane %s trial %d: %v\n%s",mode,trial,e,out)}
   t.Logf("FOUR_LANE_TRIAL mode=%s trial=%d profile=%s",mode,trial,profile)
   t.Log(string(out))
   t.Logf("FOUR_LANE_PROCESS mode=%s trial=%d profile=%s wall_seconds=%.6f user_cpu_seconds=%.6f system_cpu_seconds=%.6f",mode,trial,profile,time.Since(started).Seconds(),run.ProcessState.UserTime().Seconds(),run.ProcessState.SystemTime().Seconds())
  }
 }
 // Independently prove every unique numbered source record across all three
 // modes from actual receiver custody, including exact raw bytes. Do not
 // trust the sender's own counters or record hashes as the only proof.
 expected:=map[string]int{"observations":8192*scale,"conntrack":2048*scale,"identity":128*scale,"health":128*scale}
 seen:=map[string]map[string]map[int]bool{}
 for trial:=0;trial<trials;trial++{for _,mode:=range modes{
  key:=mode+":"+strconv.Itoa(trial);seen[key]=map[string]map[int]bool{};for stream:=range expected{seen[key][stream]=map[int]bool{}}
 }}
 entries,err=os.ReadDir(ready);if err!=nil{t.Fatal(err)}
 batches:=0
 for _,entry:=range entries{
  if !strings.HasSuffix(entry.Name(),".ready.json"){continue}
  name:=strings.TrimSuffix(entry.Name(),".ready.json")
  if name==keyName{continue}
  receipt,raw,e:=sensoringest.ReadReady(ready,name);if e!=nil{t.Fatal(e)}
  rows:=bytes.Split(raw,[]byte{'\n'})
  if len(rows)!=receipt.RecordCount+1||len(rows[len(rows)-1])!=0{t.Fatal("invalid READY record boundary",name)}
  stream:=string(receipt.Stream)
  for _,row:=range rows[:len(rows)-1]{
   var tag struct{Mode string `json:"test_mode"`;Trial int `json:"test_trial"`;Seq int `json:"test_seq"`}
   if e=json.Unmarshal(row,&tag);e!=nil{t.Fatal(e)}
   mode:=strings.TrimSpace(tag.Mode)
   byStream,ok:=seen[mode+":"+strconv.Itoa(tag.Trial)];if !ok{t.Fatal("unknown fixture mode",tag)}
   ids,ok:=byStream[stream]
   if !ok||tag.Seq<0||tag.Seq>=expected[stream]||ids[tag.Seq]{t.Fatal("duplicate/unexpected record",stream,tag)}
   if !bytes.Equal(row,expectedIntegrationRow(mode,stream,tag.Trial,tag.Seq)){t.Fatal("source bytes changed",stream,tag)}
   ids[tag.Seq]=true
  }
  batches++
 }
 for mode,streams:=range seen{for stream,ids:=range streams{if len(ids)!=expected[stream]{t.Fatal("missing records",mode,stream,len(ids),expected[stream])}}}
 t.Logf("FOUR_LANE_EXACT_READY_PASS records=%d ready_batches=%d duplicates=0 missing=0 changed=0 SQL_writes=0 profile=%s trials=%d",10496*scale*len(modes)*trials,batches,profile,trials)
}
func expectedIntegrationRow(mode,stream string,trial,i int)[]byte{
 var fields string
 switch stream{
 case "observations":fields=`"schema_version":"5","sensor_id":"sensor-a","observed":{},"context":{},"enrichment":{}`
 case "conntrack":fields=`"schema_version":"1","record_type":"conntrack_event","event_type":"new","original":{},"reply":{},"original_counters":{},"reply_counters":{}`
 case "identity":fields=`"schema_version":"1","record_type":"endpoint_identity_snapshot","endpoints":[]`
 case "health":fields=`"schema_version":"2","record_type":"sensor_health","capture":{},"conntrack":{},"identity":{},"storage":{},"producer_lifecycle":[{"stream":"observations","state":"running","since":"2026-11-20T10:45:25Z","pressure_retries":0,"pressure_expired":0}]`
 }
 return []byte(fmt.Sprintf(`{"observed_at":"2026-11-20T10:45:25Z",%s,"test_mode":%q,"test_trial":%d,"test_seq":%d}`,fields,fmt.Sprintf("%-8s",mode),trial,i))
}
