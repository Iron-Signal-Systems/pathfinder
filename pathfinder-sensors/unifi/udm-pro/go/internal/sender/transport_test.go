package sender

import (
    "bytes"
    "context"
    "crypto/tls"
    "crypto/x509"
    "encoding/json"
    "errors"
    "io"
    "net/http"
    "net/http/httptest"
    "testing"
    "time"
    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
)

func TestSealAndArtifactProof(t *testing.T){
    raw:=bytes.Repeat([]byte("{\"test\":\"repeated-record\"}\n"),300)
    d,b,e:=Seal("Gateway","observations","5","batch-001",raw)
    if e!=nil{t.Fatal(e)}
    if d.Encoding!="gzip"||d.RecordCount!=300||d.PayloadBytes!=len(raw)||len(b)>=len(raw){t.Fatal(d)}
    if e=ValidateArtifact(d,b);e!=nil{t.Fatal(e)}
    d2,b2,e:=Seal("Gateway","observations","5","batch-001",raw)
    if e!=nil||d!=d2||!bytes.Equal(b,b2){t.Fatal("unstable encoding")}
    bad:=append([]byte(nil),b...);bad[len(bad)-1]^=1
    if ValidateArtifact(d,bad)==nil{t.Fatal("corrupt artifact accepted")}
    d.RecordCount++
    if ValidateArtifact(d,b)==nil{t.Fatal("mismatched count accepted")}
    for _,raw:=range [][]byte{nil,[]byte("{}"),[]byte("{}\n\n")}{
        if _,_,e=Seal("Gateway","observations","5","batch",raw);e==nil{t.Fatal("invalid input accepted")}
    }
    if _,_,e=Seal("Gateway","observations","7","batch",[]byte("{}\n"));e==nil{t.Fatal("unapproved schema accepted")}
}
func TestDeliveryExactReceiptAndReplay(t *testing.T){
    d,encoded,e:=Seal("Gateway","observations","5","batch-002",bytes.Repeat([]byte("{\"x\":1}\n"),100))
    if e!=nil{t.Fatal(e)}
    // Test TLS client identity is required; dedicated receiver CA/SAN
    // authorization remains covered by the server-side handler tests.
    certSource:=httptest.NewTLSServer(http.NotFoundHandler())
    pair:=certSource.TLS.Certificates[0]
    certSource.Close()
    mode:=make(chan string,1)
    received:=make(chan []byte,8)
    srv:=httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
        b,err:=io.ReadAll(r.Body);if err!=nil{w.WriteHeader(400);return}
        received<-b
        if r.URL.Path!=BatchPath||r.Header.Get("X-Pathfinder-Batch-ID")!=d.BatchID||
            r.Header.Get("X-Pathfinder-Sensor-ID")!=d.SensorID||r.Header.Get("X-Pathfinder-Stream")!=d.Stream||
            r.Header.Get("X-Pathfinder-Schema-Version")!=d.SchemaVersion||r.Header.Get("Content-Encoding")!=d.Encoding{
            w.WriteHeader(400);return
        }
        m:=<-mode
        if m=="conflict"{w.WriteHeader(409);return}
        if m=="redirect"{http.Redirect(w,r,"/wrong",307);return}
        result:=response{Status:"preserved",Receipt:Receipt{SensorID:d.SensorID,Stream:d.Stream,
            BatchID:d.BatchID,SHA256:d.PayloadSHA256,RecordCount:d.RecordCount}}
        status:=201
        if m=="duplicate"{status=200;result.Status="already_preserved";result.Receipt.AlreadyPreserved=true}
        if m=="bad"{result.Receipt.RecordCount++}
        if m=="indexed"{result.Indexed=true}
        w.WriteHeader(status);json.NewEncoder(w).Encode(result)
    }))
    srv.TLS=&tls.Config{MinVersion:tls.VersionTLS13,ClientAuth:tls.RequireAnyClientCert}
    srv.StartTLS();defer srv.Close()
    roots:=x509.NewCertPool();roots.AddCert(srv.Certificate())
    c,e:=NewClient(srv.URL+BatchPath,"example.com",roots,pair,2*time.Second)
    // httptest's bundled certificate includes example.com.
    if e!=nil{t.Fatal(e)}
    defer c.CloseIdleConnections()
    for _,m:=range []string{"new","duplicate","bad","indexed","conflict","redirect"}{
        mode<-m
        got,e:=c.Deliver(context.Background(),d,encoded)
        switch m{
        case "new","duplicate":if e!=nil||got.AlreadyPreserved!=(m=="duplicate"){t.Fatalf("%s: %v %v",m,got,e)}
        case "bad","indexed":if !errors.Is(e,ErrReceipt){t.Fatalf("%s: %v",m,e)}
        case "conflict":if !errors.Is(e,ErrConflict){t.Fatal(e)}
        default:if e==nil{t.Fatal("redirect accepted")}
        }
        select{case b:=<-received:if !bytes.Equal(b,encoded){t.Fatal("retry changed bytes")};default:t.Fatal("request did not reach test receiver")}
    }
    bad:=append([]byte(nil),encoded...);bad[0]^=1
    if _,e=c.Deliver(context.Background(),d,bad);e==nil{t.Fatal("corrupt staged bytes sent")}
    if _,e=NewClient("http://example.com"+BatchPath,"example.com",roots,pair,time.Second);e==nil{t.Fatal("HTTP accepted")}
    if _,e=NewClient(srv.URL+BatchPath,"example.com",nil,pair,time.Second);e==nil{t.Fatal("implicit roots accepted")}
}

func TestCandidateReleaseMetadataDoesNotAuthorizeTransport(t *testing.T){
 raw:=[]byte("{}\n")
 d:=Descriptor{SensorID:"Gateway",Stream:"observations",SchemaVersion:CandidateObservationVersion,BatchID:"candidate",PayloadBytes:len(raw),PayloadSHA256:digest(raw),RecordCount:1,Encoding:"identity",EncodedBytes:len(raw),EncodedSHA256:digest(raw)}
 if err:=d.validate();err!=nil{t.Fatal("local release metadata rejected",err)}
 if _,_,err:=Seal(d.SensorID,d.Stream,d.SchemaVersion,d.BatchID,raw);err==nil{t.Fatal("generic transport sealing accepted candidate")}
 if _,_,err:=sealVerifiedRelease(d,raw);err==nil{t.Fatal("release transport sealing accepted candidate")}
 called:=false
 client:=&Client{http:&http.Client{Transport:roundTripCandidate(func(r *http.Request)(*http.Response,error){called=true;return nil,errors.New("unexpected transport")})},endpoint:"https://receiver.invalid"+BatchPath}
 if _,err:=client.Deliver(context.Background(),d,raw);err==nil||called{t.Fatal("candidate reached network",err)}
}
type roundTripCandidate func(*http.Request)(*http.Response,error)
func(f roundTripCandidate)RoundTrip(r *http.Request)(*http.Response,error){return f(r)}

func TestExplicitV7BulkDelivery(t *testing.T){
 raw:=[]byte("{}\n")
 d:=bulk.Descriptor{SensorID:"pi-zero2",Stream:"observations",SchemaVersion:"7",BatchID:"candidate",PayloadBytes:len(raw),PayloadSHA256:digest(raw),RecordCount:1,Encoding:"identity",EncodedBytes:len(raw),EncodedSHA256:digest(raw)}
 p,err:=bulk.BuildPlan(bulk.Manifest{Members:[]bulk.Descriptor{d}},bulk.MaxWireBytes);if err!=nil{t.Fatal(err)}
 var framed bytes.Buffer
 openMember:=func(bulk.Descriptor)(io.ReadCloser,error){return io.NopCloser(bytes.NewReader(raw)),nil}
 if _,err=bulk.Write(&framed,p.Manifest,bulk.MaxWireBytes,openMember);err!=nil{t.Fatal(err)}
 open:=func()(io.ReadCloser,error){return io.NopCloser(bytes.NewReader(framed.Bytes())),nil}
 calls:=0;status:=201;bad:=false
 client:=&Client{endpoint:"https://receiver.invalid"+BatchPath,http:&http.Client{Transport:roundTripCandidate(func(r *http.Request)(*http.Response,error){
  calls++
  if r.URL.Path!=bulk.Path||r.ContentLength!=p.WireBytes||r.Header.Get("X-Pathfinder-Sensor-ID")!=d.SensorID||r.Header.Get("X-Pathfinder-Manifest-SHA256")!=p.ID{t.Fatal("wrong bulk request")}
  b,e:=io.ReadAll(r.Body);if e!=nil||!bytes.Equal(b,framed.Bytes()){t.Fatal("changed wire bytes",e)}
  receipt:=bulk.Receipt{SensorID:d.SensorID,Stream:d.Stream,BatchID:d.BatchID,SHA256:d.PayloadSHA256,RecordCount:d.RecordCount}
  if bad{receipt.RecordCount++}
  body,e:=json.Marshal(bulk.Response{Status:"preserved",ManifestSHA256:p.ID,Receipts:[]bulk.Receipt{receipt}});if e!=nil{t.Fatal(e)}
  return &http.Response{StatusCode:status,Header:make(http.Header),Body:io.NopCloser(bytes.NewReader(body))},nil
 })}}
 if _,err=client.DeliverBulkBody(context.Background(),p,open);err==nil||calls!=0{t.Fatal("default client sent V7")}
 client.bulkObservationVersion="6"
 if _,err=client.DeliverBulkBody(context.Background(),p,open);err==nil||calls!=0{t.Fatal("V6 client sent V7")}
 client.bulkObservationVersion="7"
 status=400
 if _,err=client.DeliverBulkBody(context.Background(),p,open);err==nil{t.Fatal("receiver rejection accepted")}
 status=201;bad=true
 if _,err=client.DeliverBulkBody(context.Background(),p,open);!errors.Is(err,ErrReceipt){t.Fatal("wrong receipt accepted",err)}
 bad=false
 if _,err=client.DeliverBulkBody(context.Background(),p,open);err!=nil||calls!=3{t.Fatal(calls,err)}
 if _,err=client.Deliver(context.Background(),Descriptor(d),raw);err==nil||calls!=3{t.Fatal("single-batch V7 allowed")}
}
