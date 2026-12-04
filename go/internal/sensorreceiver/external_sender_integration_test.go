package sensorreceiver

import(
 "bytes"
 "context"
 "crypto/tls"
 "crypto/x509"
 "crypto/x509/pkix"
 "encoding/pem"
 "math/big"
 "net"
 "net/http"
 "net/http/httptest"
 "net/url"
 "os"
 "os/exec"
 "path/filepath"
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
}
