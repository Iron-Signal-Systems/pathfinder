//go:build linux || freebsd || darwin

package main

import(
 "context"
 "crypto/ecdsa"
 "crypto/elliptic"
 "crypto/rand"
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
 "path/filepath"
 "sync/atomic"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/sensors/unifi/udm-pro/internal/sender"
)
func TestCredentialReloadAndRevokedReceiver(t *testing.T){
 now:=time.Now().UTC().Truncate(time.Second)
 root,err:=filepath.EvalSymlinks(t.TempDir());if err!=nil{t.Fatal(err)}
 if err=os.Chmod(root,0700);err!=nil{t.Fatal(err)}
 key,err:=ecdsa.GenerateKey(elliptic.P256(),rand.Reader);if err!=nil{t.Fatal(err)}
 caT:=&x509.Certificate{SerialNumber:big.NewInt(1),Subject:pkix.Name{CommonName:"test issuer"},SubjectKeyId:[]byte{1,2,3},IsCA:true,BasicConstraintsValid:true,KeyUsage:x509.KeyUsageCertSign|x509.KeyUsageCRLSign,NotBefore:now.Add(-time.Hour),NotAfter:now.Add(time.Hour)}
 der,err:=x509.CreateCertificate(rand.Reader,caT,caT,&key.PublicKey,key);if err!=nil{t.Fatal(err)}
 ca,err:=x509.ParseCertificate(der);if err!=nil{t.Fatal(err)}
 caPEM:=pem.EncodeToMemory(&pem.Block{Type:"CERTIFICATE",Bytes:der})
 write:=func(path string,b []byte){t.Helper();if err:=os.WriteFile(path,b,0600);err!=nil{t.Fatal(err)}}
 issue:=func(template *x509.Certificate)([]byte,[]byte){
  t.Helper()
  k,err:=ecdsa.GenerateKey(elliptic.P256(),rand.Reader);if err!=nil{t.Fatal(err)}
  der,err:=x509.CreateCertificate(rand.Reader,template,ca,&k.PublicKey,key);if err!=nil{t.Fatal(err)}
  kd,err:=x509.MarshalECPrivateKey(k);if err!=nil{t.Fatal(err)}
  return pem.EncodeToMemory(&pem.Block{Type:"CERTIFICATE",Bytes:der}),pem.EncodeToMemory(&pem.Block{Type:"EC PRIVATE KEY",Bytes:kd})
 }
 serverT:=&x509.Certificate{SerialNumber:big.NewInt(42),NotBefore:now.Add(-time.Minute),NotAfter:now.Add(time.Hour),IPAddresses:[]net.IP{net.ParseIP("127.0.0.1")},ExtKeyUsage:[]x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},KeyUsage:x509.KeyUsageDigitalSignature}
 serverCert,serverKey:=issue(serverT);pair,err:=tls.X509KeyPair(serverCert,serverKey);if err!=nil{t.Fatal(err)}
 roots:=x509.NewCertPool();roots.AddCert(ca)
 var requests atomic.Int64
 var remote atomic.Value
 srv:=httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){remote.Store(r.RemoteAddr);requests.Add(1);w.WriteHeader(503)}))
 srv.TLS=&tls.Config{MinVersion:tls.VersionTLS13,ClientAuth:tls.RequireAndVerifyClientCert,ClientCAs:roots,Certificates:[]tls.Certificate{pair}}
 srv.StartTLS();defer srv.Close()
 c:=Config{Endpoint:srv.URL+sender.BatchPath,ServerName:"127.0.0.1",ClientURI:"spiffe://test/sensor/Gateway",TimeoutSeconds:3,Certificate:filepath.Join(root,"client.pem"),PrivateKey:filepath.Join(root,"client.key"),TrustCA:filepath.Join(root,"ca.pem"),ReceiverCRL:filepath.Join(root,"crl.pem"),CRLCheckpoint:filepath.Join(root,"checkpoint.pem")}
 uri,_:=url.Parse(c.ClientURI)
 clientTemplate:=func(n int64)*x509.Certificate{return &x509.Certificate{SerialNumber:big.NewInt(n),NotBefore:now.Add(-time.Minute),NotAfter:now.Add(time.Hour),URIs:[]*url.URL{uri},ExtKeyUsage:[]x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},KeyUsage:x509.KeyUsageDigitalSignature}}
 cert1,key1:=issue(clientTemplate(10));cert2,key2:=issue(clientTemplate(11))
 write(c.Certificate,cert1);write(c.PrivateKey,key1);write(c.TrustCA,caPEM)
 makeCRL:=func(n int64,revoked bool)[]byte{
  t.Helper();r:=&x509.RevocationList{Number:big.NewInt(n),ThisUpdate:now.Add(-time.Minute),NextUpdate:now.Add(time.Hour)}
  if revoked{r.RevokedCertificateEntries=[]x509.RevocationListEntry{{SerialNumber:serverT.SerialNumber,RevocationTime:now.Add(-time.Minute)}}}
  der,err:=x509.CreateRevocationList(rand.Reader,r,ca,key);if err!=nil{t.Fatal(err)}
  return pem.EncodeToMemory(&pem.Block{Type:"X509 CRL",Bytes:der})
 }
 clean:=makeCRL(1,false);write(c.ReceiverCRL,clean)
 m:=&credentialManager{config:c};defer m.Close()
 if err=m.refresh();err!=nil{t.Fatal(err)}
 if m.status().Generation!=1{t.Fatal(m.status())}
 d,b,err:=sender.Seal("Gateway","observations","5","one",[]byte("{}\n"));if err!=nil{t.Fatal(err)}
 send:=func(){t.Helper();if _,err:=m.Deliver(context.Background(),d,b);err==nil{t.Fatal("test endpoint cannot acknowledge")}}
 send();if requests.Load()!=1{t.Fatal("valid TLS failed")}
 write(c.Certificate,cert2)
 if err=m.refresh();err==nil||m.status().State!="delivery_suspended"{t.Fatal("mismatched key accepted",err)}
 send();if requests.Load()!=1{t.Fatal("suspended manager transmitted")}
 write(c.PrivateKey,key2)
 if err=m.refresh();err!=nil||m.status().Generation!=2{t.Fatal(err,m.status())}
 send();if requests.Load()!=2{t.Fatal("replacement failed")}
 if err=m.refresh();err!=nil||m.status().Generation!=2{t.Fatal("unchanged generation rotated",err)}
 previousRemote:=remote.Load().(string)
 send();if requests.Load()!=3||remote.Load().(string)!=previousRemote{t.Fatal("valid same-generation connection not reused")}
 write(c.ReceiverCRL,makeCRL(2,true))
 if err=m.refresh();err!=nil{t.Fatal(err)}
 send();if requests.Load()!=3{t.Fatal("revoked receiver reached HTTP handler")}
 write(c.ReceiverCRL,clean)
 if err=m.refresh();err==nil||m.status().State!="delivery_suspended"{t.Fatal("CRL rollback accepted",err)}
 send();if requests.Load()!=3{t.Fatal("rollback permitted transmission")}
 m.Close()
 restarted:=&credentialManager{config:c};defer restarted.Close()
 if err=restarted.refresh();err==nil{t.Fatal("restart accepted rolled-back CRL")}
 if restarted.status().State!="delivery_suspended"{t.Fatal(restarted.status())}
}
