package sensorreceiver

import (
 "crypto/rand"
 "crypto/tls"
 "crypto/x509"
 "crypto/x509/pkix"
 "encoding/pem"
 "math/big"
 "net/http"
 "net/http/httptest"
 "os"
 "path/filepath"
 "testing"
 "time"
 "net/url"
 "strings"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
)

func TestClientRevocationRefresh(t *testing.T){
 now:=time.Now().Truncate(time.Second)
 _,ca,key:=certificate(t,nil,nil,&x509.Certificate{SerialNumber:big.NewInt(1),Subject:pkix.Name{CommonName:"client issuer"},NotBefore:now.Add(-time.Hour),NotAfter:now.Add(time.Hour),IsCA:true,BasicConstraintsValid:true,KeyUsage:x509.KeyUsageCertSign|x509.KeyUsageCRLSign})
 san,_:=url.Parse("spiffe://pathfinder.test/sensor/sensor-a")
 _,leaf,_:=certificate(t,ca,key,&x509.Certificate{SerialNumber:big.NewInt(2),NotBefore:now.Add(-time.Hour),NotAfter:now.Add(time.Hour),URIs:[]*url.URL{san}})
 root:=pem.EncodeToMemory(&pem.Block{Type:"CERTIFICATE",Bytes:ca.Raw})
 path:=filepath.Join(t.TempDir(),"clients.pem")
 write:=func(number int64,revoked bool,expiry time.Time){
  t.Helper()
  tmpl:=&x509.RevocationList{Number:big.NewInt(number),ThisUpdate:now.Add(-time.Minute),NextUpdate:expiry}
  if revoked{tmpl.RevokedCertificateEntries=[]x509.RevocationListEntry{{SerialNumber:leaf.SerialNumber,RevocationTime:now.Add(-time.Minute)}}}
  raw,e:=x509.CreateRevocationList(rand.Reader,tmpl,ca,key);if e!=nil{t.Fatal(e)}
  temp:=path+".new"
  if e=os.WriteFile(temp,pem.EncodeToMemory(&pem.Block{Type:"X509 CRL",Bytes:raw}),0600);e!=nil{t.Fatal(e)}
  if e=os.Rename(temp,path);e!=nil{t.Fatal(e)}
 }
 write(1,false,now.Add(time.Hour))
 stateDir:=t.TempDir();if e:=os.Chmod(stateDir,0700);e!=nil{t.Fatal(e)}
 c,e:=OpenClientRevocation(path,stateDir,root,nil,nil);if e!=nil{t.Fatal(e)}
 defer func(){if c!=nil{c.Close()}}()
 state:=tls.ConnectionState{HandshakeComplete:true,PeerCertificates:[]*x509.Certificate{leaf},VerifiedChains:[][]*x509.Certificate{{leaf,ca}}}
 if e=c.Verify(state);e!=nil{t.Fatal(e)}
 store,e:=sensoringest.OpenCustody(filepath.Join(t.TempDir(),"custody"));if e!=nil{t.Fatal(e)}
 h,e:=NewBoundedHandler(store,IdentityPolicy{san.String():"sensor-a"},1,c.Verify);if e!=nil{t.Fatal(e)}
 post:=func()int{
  req:=httptest.NewRequest("POST",BatchPath,strings.NewReader(observationRow))
  req.TLS=&state
  req.Header.Set("X-Pathfinder-Sensor-ID","sensor-a")
  req.Header.Set("Content-Type","application/x-ndjson")
  req.Header.Set("X-Pathfinder-Stream","observations")
  req.Header.Set("X-Pathfinder-Schema-Version","5")
  req.Header.Set("X-Pathfinder-Batch-ID","crl-test")
  w:=httptest.NewRecorder();h.ServeHTTP(w,req);return w.Code
 }
 if got:=post();got!=http.StatusCreated{t.Fatal(got)}
 write(2,true,now.Add(time.Hour))
 _ = c.refresh(time.Now())
 if got:=post();got!=http.StatusUnauthorized{t.Fatal("reused connection accepted revoked certificate",got)}
 write(1,false,now.Add(time.Hour))
 _ = c.refresh(time.Now())
 if e=c.Verify(state);e==nil{t.Fatal("rollback accepted")}
 c.Close();c=nil
 if reopened,e:=OpenClientRevocation(path,stateDir,root,nil,nil);e==nil{reopened.Close();t.Fatal("restart accepted older CRL")}
 write(2,true,now.Add(time.Hour))
 // Same-number content must be byte-identical; use a strictly newer CRL.
 write(3,true,now.Add(time.Hour))
 c,e=OpenClientRevocation(path,stateDir,root,nil,nil);if e!=nil{t.Fatal(e)}
 write(4,false,now.Add(time.Hour))
 _ = c.refresh(time.Now())
 if e=c.Verify(state);e!=nil{t.Fatal(e)}
 if e=os.Remove(path);e!=nil{t.Fatal(e)}
 _ = c.refresh(time.Now())
 if e=c.Verify(state);e==nil{t.Fatal("missing CRL accepted")}
 write(5,false,now.Add(-time.Second))
 _ = c.refresh(time.Now())
 if e=c.Verify(state);e==nil{t.Fatal("expired CRL accepted")}
 for _,n:=range []int{0,9}{if _,e=NewBoundedHandler(store,IdentityPolicy{san.String():"sensor-a"},n,c.Verify);e==nil{t.Fatal("invalid worker cap accepted",n)}}
}
