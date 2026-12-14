package sensorreceiver

import(
 "bytes"
 "compress/gzip"
 "crypto/rand"
 "crypto/sha256"
 "crypto/tls"
 "crypto/x509"
 "crypto/x509/pkix"
 "encoding/hex"
 "encoding/json"
 "encoding/pem"
 "io"
 "math/big"
 "net"
 "net/http"
 "net/http/httptest"
 "net/url"
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
 v7 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv7"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
)

// Real TLS 1.3 connections, dedicated trust, URI identity, CRL checks,
// and the retained V7/wireless custody epoch. No production certificate,
// external address, or SQL fixture is required.
func TestRetainedMutualTLSBulk(t *testing.T){
 now:=time.Now().UTC().Truncate(time.Second)
 _,ca,caKey:=certificate(t,nil,nil,&x509.Certificate{SerialNumber:big.NewInt(1),Subject:pkix.Name{CommonName:"Retained test CA"},NotBefore:now.Add(-time.Hour),NotAfter:now.Add(time.Hour),IsCA:true,BasicConstraintsValid:true,KeyUsage:x509.KeyUsageCertSign|x509.KeyUsageCRLSign})
 roots:=x509.NewCertPool();roots.AddCert(ca)
 server,_,_:=certificate(t,ca,caKey,&x509.Certificate{SerialNumber:big.NewInt(2),NotBefore:now.Add(-time.Hour),NotAfter:now.Add(time.Hour),KeyUsage:x509.KeyUsageDigitalSignature,ExtKeyUsage:[]x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},IPAddresses:[]net.IP{net.ParseIP("127.0.0.1")}})
 uri,_:=url.Parse("spiffe://pathfinder.test/sensor/sensor-a")
 unknown,_:=url.Parse("spiffe://pathfinder.test/sensor/unregistered")
 issue:=func(serial int64,u *url.URL)tls.Certificate{
  p,_,_:=certificate(t,ca,caKey,&x509.Certificate{SerialNumber:big.NewInt(serial),NotBefore:now.Add(-time.Hour),NotAfter:now.Add(time.Hour),KeyUsage:x509.KeyUsageDigitalSignature,ExtKeyUsage:[]x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},URIs:[]*url.URL{u}})
  return p
 }
 authorized,unregistered:=issue(3,uri),issue(4,unknown)
 crlDir:=t.TempDir();crl:=filepath.Join(crlDir,"client.pem")
 writeCRL:=func(number int64,revoked bool){
  t.Helper()
  list:=&x509.RevocationList{Number:big.NewInt(number),ThisUpdate:now.Add(-time.Minute),NextUpdate:now.Add(time.Hour)}
  if revoked{list.RevokedCertificateEntries=[]x509.RevocationListEntry{{SerialNumber:big.NewInt(3),RevocationTime:now.Add(-time.Second)}}}
  der,e:=x509.CreateRevocationList(rand.Reader,list,ca,caKey);if e!=nil{t.Fatal(e)}
  if e=os.WriteFile(crl+".new",pem.EncodeToMemory(&pem.Block{Type:"X509 CRL",Bytes:der}),0600);e!=nil{t.Fatal(e)}
  if e=os.Rename(crl+".new",crl);e!=nil{t.Fatal(e)}
 }
 writeCRL(1,false)
 crlState:=t.TempDir();if e:=os.Chmod(crlState,0700);e!=nil{t.Fatal(e)}
 rev,e:=OpenClientRevocation(crl,crlState,pem.EncodeToMemory(&pem.Block{Type:"CERTIFICATE",Bytes:ca.Raw}),nil,nil);if e!=nil{t.Fatal(e)}
 defer rev.Close()
 ready,broot,croot:=t.TempDir(),t.TempDir(),t.TempDir()
 for _,dir:=range []string{ready,broot,croot}{if e=os.Chmod(dir,0750);e!=nil{t.Fatal(e)}}
 store,e:=sensoringest.OpenReadyCustodyV7Wireless(ready);if e!=nil{t.Fatal(e)}
 contract:=strings.Repeat("a",64)
 if e=store.EnableCorrelationRetirementCandidate(sensoringest.CorrelationRetirementConfig{BRoot:broot,CRoot:croot,ContractSHA256:contract});e!=nil{t.Fatal(e)}
 h,e:=NewAdaptiveHandler(store,IdentityPolicy{uri.String():"sensor-a"},1,4,rev.Verify);if e!=nil{t.Fatal(e)}
 if e=h.EnableBulk(bulk.MaxWireBytes);e!=nil{t.Fatal(e)}
 srv:=httptest.NewUnstartedServer(h)
 srv.TLS=&tls.Config{MinVersion:tls.VersionTLS13,ClientAuth:tls.RequireAndVerifyClientCert,ClientCAs:roots,Certificates:[]tls.Certificate{server},VerifyConnection:rev.Verify}
 srv.StartTLS();defer srv.Close()
 client:=func(certs ...tls.Certificate)*http.Client{
  c:=&http.Client{Timeout:10*time.Second,Transport:&http.Transport{TLSClientConfig:&tls.Config{MinVersion:tls.VersionTLS13,RootCAs:roots,Certificates:certs}}}
  t.Cleanup(c.CloseIdleConnections);return c
 }
 good,bad,anon:=client(authorized),client(unregistered),client()
 type member struct{stream,version,id string;raw []byte}
 o:=v5.New();o.SensorID="sensor-a";o.ObservedAt=now;o.Observed.Network.Protocol="tcp"
 base,e:=v6.FromV5(o);if e!=nil{t.Fatal(e)}
 record:=v7.Record{Record:base};record.SchemaVersion=v7.Version
 raw,e:=v7.AppendCanonical(nil,record);if e!=nil{t.Fatal(e)}
 line:=func(b []byte)[]byte{return append(b,'\n')}
 day:=now.Truncate(5*time.Minute)
 ssid:="4c6162";address:="001122334455"
 wifi:=w.WiFiRecord{SchemaVersion:1,SensorID:"sensor-a",CaptureInstance:"mtls",InterfaceName:"wlan0",CaptureMethod:"passive_frame",TimestampSource:"driver_clock",Kind:"beacon",DecodeState:"complete",WindowSeconds:300,WindowStartNS:day.UnixNano(),FirstNS:day.UnixNano()+1,LastNS:day.UnixNano()+2,Count:3,Facts:w.WiFiFacts{SSIDHex:&ssid}}
 classic:=w.ClassicRecord{SchemaVersion:1,SensorID:"sensor-a",CaptureInstance:"mtls",InterfaceName:"hci0",CaptureMethod:"active_discovery",TimestampSource:"api_report",Kind:"inquiry_result",DecodeState:"complete",WindowSeconds:300,WindowStartNS:day.UnixNano(),FirstNS:day.UnixNano()+1,LastNS:day.UnixNano()+2,Count:3,Facts:w.ClassicFacts{Address:&w.Address{Kind:"classic_bdaddr",ValueHex:&address}}}
 le:=w.LERecord{SchemaVersion:1,SensorID:"sensor-a",CaptureInstance:"mtls",InterfaceName:"hci0",CaptureMethod:"passive_report",TimestampSource:"api_report",Kind:"advertisement",DecodeState:"complete",WindowSeconds:300,WindowStartNS:day.UnixNano(),FirstNS:day.UnixNano()+1,LastNS:day.UnixNano()+2,Count:3,Facts:w.LEFacts{Address:&w.Address{Kind:"public",ValueHex:&address}}}
 wr,e:=w.Encode(wifi);if e!=nil{t.Fatal(e)}
 cache:=wifi;cache.Kind="cache_read";cache.CaptureMethod="cached_report";cache.TimestampSource="api_report"
 bssid:="02:11:22:33:44:55";cache.Facts.BSSID=&bssid
 cacheRaw,e:=w.Encode(cache);if e!=nil{t.Fatal(e)}
 cr,e:=w.Encode(classic);if e!=nil{t.Fatal(e)}
 lr,e:=w.Encode(le);if e!=nil{t.Fatal(e)}
 members:=[]member{
  {"observations","7","mtls-obs",line(raw)},
  {"conntrack","1","mtls-ct",[]byte(`{"observed_at":"2026-11-20T10:45:25Z","schema_version":"1","record_type":"conntrack_event","event_type":"new","original":{},"reply":{},"original_counters":{},"reply_counters":{}}`+"\n")},
  {"identity","1","mtls-id",[]byte(`{"observed_at":"2026-11-20T10:45:25Z","schema_version":"1","record_type":"endpoint_identity_snapshot","endpoints":[]}`+"\n")},
  {"health","2","mtls-health",[]byte(`{"observed_at":"2026-11-20T10:45:25Z","schema_version":"2","record_type":"sensor_health","capture":{},"conntrack":{},"identity":{},"storage":{},"producer_lifecycle":[{"stream":"observations","state":"running","since":"2026-11-20T10:45:25Z","pressure_retries":0,"pressure_expired":0}]}`+"\n")},
  {"wifi","1","mtls-wifi",line(wr)},{"wifi","1","mtls-cache-read",line(cacheRaw)},{"bluetooth_classic","1","mtls-classic",line(cr)},{"bluetooth_le","1","mtls-le",line(lr)},
 }
 send:=func(c *http.Client,claimed string,items []member)(int,bulk.Response,error){
  t.Helper()
  var wire bytes.Buffer;manifest:=bulk.Manifest{};encoded:=map[string][]byte{}
  for _,m:=range items{
   var buf bytes.Buffer;gz:=gzip.NewWriter(&buf)
   if _,x:=gz.Write(m.raw);x!=nil{t.Fatal(x)};if x:=gz.Close();x!=nil{t.Fatal(x)}
   original,packed:=sha256.Sum256(m.raw),sha256.Sum256(buf.Bytes())
   manifest.Members=append(manifest.Members,bulk.Descriptor{SensorID:"sensor-a",Stream:m.stream,SchemaVersion:m.version,BatchID:m.id,PayloadSHA256:hex.EncodeToString(original[:]),PayloadBytes:len(m.raw),RecordCount:1,Encoding:"gzip",EncodedSHA256:hex.EncodeToString(packed[:]),EncodedBytes:buf.Len()})
   encoded[m.id]=buf.Bytes()
  }
  p,x:=bulk.Write(&wire,manifest,bulk.MaxWireBytes,func(d bulk.Descriptor)(io.ReadCloser,error){return io.NopCloser(bytes.NewReader(encoded[d.BatchID])),nil});if x!=nil{t.Fatal(x)}
  req,x:=http.NewRequest(http.MethodPost,srv.URL+bulk.Path,bytes.NewReader(wire.Bytes()));if x!=nil{t.Fatal(x)}
  req.Header.Set("Content-Type",bulk.MediaType);req.Header.Set("X-Pathfinder-Sensor-ID",claimed);req.Header.Set("X-Pathfinder-Manifest-SHA256",p.ID)
  res,x:=c.Do(req);if x!=nil{return 0,bulk.Response{},x};defer res.Body.Close()
  var r bulk.Response
  if res.StatusCode==201{if x=json.NewDecoder(res.Body).Decode(&r);x!=nil{return res.StatusCode,r,x};x=bulk.ValidateResponse(p,r)}else{_,x=io.Copy(io.Discard,res.Body)}
  return res.StatusCode,r,x
 }
 status,r,e:=send(good,"sensor-a",members);if e!=nil||status!=201||len(r.Receipts)!=8{t.Fatal("initial",status,r,e)}
 for _,m:=range members{
  key,x:=sensoringest.ReadyKey("sensor-a",sensoringest.Stream(m.stream),m.id);if x!=nil{t.Fatal(x)}
  receipt,actual,x:=sensoringest.ReadReady(ready,key);if x!=nil||receipt.SchemaVersion!=m.version||receipt.RecordCount!=1||!bytes.Equal(actual,m.raw){t.Fatal("exact READY",m.stream,receipt,x)}
 }
 status,r,e=send(good,"sensor-a",members);if e!=nil||status!=201{t.Fatal("replay",status,e)}
 for _,receipt:=range r.Receipts{if !receipt.AlreadyPreserved{t.Fatal("replay not identified",receipt)}}
 if status,_,e=send(bad,"sensor-a",members);e!=nil||status!=401{t.Fatal("unregistered",status,e)}
 if status,_,e=send(good,"sensor-b",members);e!=nil||status!=403{t.Fatal("forged identity",status,e)}
 if _,_,e=send(anon,"sensor-a",members);e==nil{t.Fatal("anonymous accepted")}
 legacy,e:=v6.Encode(o);if e!=nil{t.Fatal(e)}
 forbidden:=[]member{{"conntrack","1","no-partial",members[1].raw},{"observations","6","no-v6",line(legacy)}}
 if status,_,e=send(good,"sensor-a",forbidden);e!=nil||status!=422{t.Fatal("mixed V6 rejection",status,e)}
 for _,m:=range forbidden{key,x:=sensoringest.ReadyKey("sensor-a",sensoringest.Stream(m.stream),m.id);if x!=nil{t.Fatal(x)};if _,x=os.Stat(filepath.Join(ready,key+".ready.json"));!os.IsNotExist(x){t.Fatal("invalid manifest partially published",m.id,x)}}
 writeCRL(2,true);_ = rev.refresh(time.Now())
 // Existing transport may reuse a TLS session; request-level revocation
 // must reject it, or a fresh handshake must fail.
 if status,_,e=send(good,"sensor-a",members);e==nil&&status!=401{t.Fatal("revoked session accepted",status)}
 if _,_,e=send(client(authorized),"sensor-a",members);e==nil{t.Fatal("revoked certificate handshake accepted")}
 t.Log("RETAINED_MTLS_BULK_PASS families=7 V7_only=true replay=true identity=true revocation=true")
}
