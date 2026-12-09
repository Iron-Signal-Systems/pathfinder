// Package sender implements the sensor-side delivery contract. It does not
// own capture, retention or a durable spool. Those must independently prove
// a sealed artifact and persist a matching receipt before any reclamation.
package sender

import (
    "bytes"
    "compress/gzip"
    "context"
    "crypto/sha256"
    "crypto/tls"
    "crypto/x509"
    "encoding/hex"
    "encoding/json"
    "errors"
    "fmt"
    "io"
    "net"
    "net/http"
    "net/url"
    "regexp"
    "strings"
    "time"
    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
)

const (
    BatchPath = "/v1/sensor/batches"
    MaxBatchBytes = 8 << 20
    MaxBatchRecords = 25000
    MaxManagedBatchBytes = bulk.MaxMemberBytes
    MaxManagedBatchRecords = bulk.MaxMemberRecords
    // Independent record safety bound, matching receiver and V6 archive.
    MaxManagedRecordBytes = 4 << 20
    maxReceiptBytes = 16 << 10
)
var (
    ErrConflict = errors.New("sender: receiver batch identity conflict")
    ErrReceipt = errors.New("sender: invalid or mismatched custody receipt")
    identity = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)
)

// Descriptor is the immutable identity and byte/count facts of a staged
// delivery. A future durable queue must persist these with the encoded bytes.
type Descriptor struct {
    SensorID string `json:"sensor_id"`
    Stream string `json:"stream"`
    SchemaVersion string `json:"schema_version"`
    BatchID string `json:"batch_id"`
    PayloadSHA256 string `json:"payload_sha256"`
    PayloadBytes int `json:"payload_bytes"`
    RecordCount int `json:"record_count"`
    Encoding string `json:"encoding"`
    EncodedSHA256 string `json:"encoded_sha256"`
    EncodedBytes int `json:"encoded_bytes"`
}

type Receipt struct {
    SensorID string `json:"sensor_id"`
    Stream string `json:"stream"`
    BatchID string `json:"batch_id"`
    SHA256 string `json:"sha256"`
    RecordCount int `json:"record_count"`
    AlreadyPreserved bool `json:"already_preserved"`
}
type response struct {
    Status string `json:"status"`
    Receipt Receipt `json:"receipt"`
    Indexed bool `json:"indexed"`
}

func digest(b []byte) string { d:=sha256.Sum256(b);return hex.EncodeToString(d[:]) }
func validDigest(s string) bool {
    b,e:=hex.DecodeString(s)
    return e==nil&&len(b)==sha256.Size&&s==strings.ToLower(s)
}
// ManagedObservationVersion is the first managed deployment profile.
// Historical V5 remains supported by the transport for offline replay.
const ManagedObservationVersion = "6"
// V7 requires explicit versioned bulk transport; legacy single-batch delivery remains disabled.
const CandidateObservationVersion = "7"

func supported(stream,version string) bool {
    switch stream {
    case "observations": return version=="5"||version==ManagedObservationVersion||version==CandidateObservationVersion
    case "conntrack","identity": return version=="1"
    case "health": return version=="2"
    default:return false
    }
}
// Candidate radio custody uses the same descriptor format but is not
// authorized for network transport. Keep transport support separate.
func wirelessLocal(stream,version string)bool{return (stream=="wifi"||stream=="bluetooth_classic"||stream=="bluetooth_le")&&version=="1"}
func supportedLocal(stream,version string)bool{return supported(stream,version)||wirelessLocal(stream,version)}
func (d Descriptor) validate() error {
    if !identity.MatchString(d.SensorID)||!identity.MatchString(d.BatchID)||
        !supportedLocal(d.Stream,d.SchemaVersion)||d.PayloadBytes<1||d.PayloadBytes>MaxManagedBatchBytes||
        d.RecordCount<1||d.RecordCount>MaxManagedBatchRecords||d.EncodedBytes<1||d.EncodedBytes>MaxManagedBatchBytes||
        !validDigest(d.PayloadSHA256)||!validDigest(d.EncodedSHA256)||
        (d.Encoding!="gzip"&&d.Encoding!="identity"){
        return errors.New("sender: invalid staged batch descriptor")
    }
    if d.Encoding=="identity"&&(d.PayloadBytes!=d.EncodedBytes||d.PayloadSHA256!=d.EncodedSHA256){
        return errors.New("sender: identity encoding facts differ")
    }
    return nil
}

// Seal encodes a complete bounded NDJSON batch once. BatchID is assigned by
// the source custody scheduler; callers must reuse it on all retries.
// The receiver validates the actual source schema and identity of every record.
func Seal(sensor,stream,version,batch string,raw []byte)(Descriptor,[]byte,error){
    var d Descriptor
    if !supported(stream,version){return d,nil,errors.New("sender: stream not admitted for transport sealing")}
    // Local candidate release metadata is not transport admission.
    if stream=="observations"&&version==CandidateObservationVersion{return d,nil,errors.New("sender: V7 transport sealing not enabled")}
    if len(raw)==0||len(raw)>MaxBatchBytes||raw[len(raw)-1]!='\n'{
        return d,nil,errors.New("sender: invalid NDJSON batch length")
    }
    n:=bytes.Count(raw,[]byte{'\n'})
    if n<1||n>MaxBatchRecords{return d,nil,errors.New("sender: invalid record count")}
    start:=0
    for i,b:=range raw{
        if b=='\n'{
            if len(bytes.TrimSpace(raw[start:i]))==0{return d,nil,errors.New("sender: empty record")}
            start=i+1
        }
    }
    d=Descriptor{SensorID:sensor,Stream:stream,SchemaVersion:version,BatchID:batch,
        PayloadSHA256:digest(raw),PayloadBytes:len(raw),RecordCount:n}
    return sealVerifiedRelease(d,raw)
}

// Private helper only for raw bytes proven by Seal or ReleaseSpool.load.
// Descriptor's raw facts are immutable, and receiver validates them again.
func sealVerifiedRelease(d Descriptor,raw []byte)(Descriptor,[]byte,error){
    if !supported(d.Stream,d.SchemaVersion){return Descriptor{},nil,errors.New("sender: stream not admitted for transport sealing")}
    if d.Stream=="observations"&&d.SchemaVersion==CandidateObservationVersion{return Descriptor{},nil,errors.New("sender: V7 transport sealing not enabled")}
    if len(raw)!=d.PayloadBytes||len(raw)==0||len(raw)>MaxBatchBytes||d.RecordCount>MaxBatchRecords{return Descriptor{},nil,ErrConflict}
    var buf bytes.Buffer
    gz,e:=gzip.NewWriterLevel(&buf,gzip.BestSpeed)
    if e!=nil{return Descriptor{},nil,e}
    if _,e=gz.Write(raw);e!=nil{gz.Close();return Descriptor{},nil,e}
    if e=gz.Close();e!=nil{return Descriptor{},nil,e}
    encoded:=buf.Bytes()
    d.Encoding="gzip"
    // Avoid exceeding the receiver's independent compressed-byte limit.
    if len(encoded)>=len(raw){encoded=append([]byte(nil),raw...);d.Encoding="identity"}
    d.EncodedBytes=len(encoded);d.EncodedSHA256=digest(encoded)
    if e=d.validate();e!=nil{return Descriptor{},nil,e}
    return d,encoded,nil
}

// ValidateArtifact is the bounded recovery-time proof of the complete staged
// artifact. It is not an authentication or source-record validation operation.
func ValidateArtifact(d Descriptor,encoded []byte)error{
    if e:=d.validate();e!=nil{return e}
    if d.PayloadBytes>MaxBatchBytes||d.EncodedBytes>MaxBatchBytes||d.RecordCount>MaxBatchRecords{return ErrConflict}
    if len(encoded)!=d.EncodedBytes||digest(encoded)!=d.EncodedSHA256{return errors.New("sender: encoded artifact mismatch")}
    var r io.Reader=bytes.NewReader(encoded)
    if d.Encoding=="gzip"{
        gz,e:=gzip.NewReader(r);if e!=nil{return e};defer gz.Close();r=gz
    }
    raw,e:=io.ReadAll(io.LimitReader(r,int64(d.PayloadBytes)+1));if e!=nil{return e}
    if len(raw)!=d.PayloadBytes||digest(raw)!=d.PayloadSHA256||raw[len(raw)-1]!='\n'||bytes.Count(raw,[]byte{'\n'})!=d.RecordCount{
        return errors.New("sender: decoded artifact mismatch")
    }
    return nil
}

type Client struct{
    endpoint string
    http *http.Client
    expires time.Time
    bulkObservationVersion string
    wirelessAdmission bool
}
// NewClient has no system trust fallback, no proxy and no redirect. The
// receiver's certificate must match the explicitly configured server name.
// A dedicated client certificate is required; authorization is server-side.
func NewClient(endpoint,serverName string,roots *x509.CertPool,certificate tls.Certificate,timeout time.Duration)(*Client,error){
    return newClient(endpoint,serverName,roots,certificate,timeout,nil)
}
// NewClientWithRevocation requires a current CRL for every non-anchor
// certificate on at least one normally verified server chain.
func NewClientWithRevocation(endpoint,serverName string,roots *x509.CertPool,certificate tls.Certificate,timeout time.Duration,policy *RevocationPolicy)(*Client,error){
    if policy==nil{return nil,ErrRevocation}
    return newClient(endpoint,serverName,roots,certificate,timeout,policy)
}
func newClient(endpoint,serverName string,roots *x509.CertPool,certificate tls.Certificate,timeout time.Duration,policy *RevocationPolicy)(*Client,error){
    return newClientWithDialer(endpoint,serverName,roots,certificate,timeout,policy,&net.Dialer{})
}

// NewClientWithRevocationAndEgress keeps all receiver authentication and
// lifetime rules, while explicitly selecting the underlying network dialer.
func NewClientWithRevocationAndEgress(endpoint,serverName string,roots *x509.CertPool,certificate tls.Certificate,timeout time.Duration,policy *RevocationPolicy,egress EgressConfig)(*Client,error){
    if policy==nil{return nil,ErrRevocation}
    dialer,err:=NewEgressDialer(egress);if err!=nil{return nil,err}
    dial:=dialer.DialContext
    if egress.RegistrationSocket!=""{dial,err=registeredReceiverDialer(egress,dialer);if err!=nil{return nil,err}}
    return newClientWithDialFunc(endpoint,serverName,roots,certificate,timeout,policy,dial)
}
// NewVersionedBulkClient requires revocation validation and a selected managed
// observation version. V7 is never enabled on the legacy single-batch path.
func NewVersionedBulkClient(endpoint,serverName string,roots *x509.CertPool,certificate tls.Certificate,timeout time.Duration,policy *RevocationPolicy,egress EgressConfig,version string,wireless ...bool)(*Client,error){
    if version!=ManagedObservationVersion&&version!=CandidateObservationVersion{return nil,errors.New("sender: unsupported managed bulk observation version")}
    c,err:=NewClientWithRevocationAndEgress(endpoint,serverName,roots,certificate,timeout,policy,egress)
    if err!=nil{return nil,err}
    if len(wireless)>1||len(wireless)==1&&wireless[0]&&version!=CandidateObservationVersion{return nil,errors.New("sender: invalid wireless admission")}
    c.wirelessAdmission=len(wireless)==1&&wireless[0]
    c.bulkObservationVersion=version
    return c,nil
}
func newClientWithDialer(endpoint,serverName string,roots *x509.CertPool,certificate tls.Certificate,timeout time.Duration,policy *RevocationPolicy,dialer *net.Dialer)(*Client,error){
    return newClientWithDialFunc(endpoint,serverName,roots,certificate,timeout,policy,dialer.DialContext)
}
func newClientWithDialFunc(endpoint,serverName string,roots *x509.CertPool,certificate tls.Certificate,timeout time.Duration,policy *RevocationPolicy,dial func(context.Context,string,string)(net.Conn,error))(*Client,error){
    u,e:=url.Parse(endpoint)
    if e!=nil||u.Scheme!="https"||u.Hostname()==""||u.Path!=BatchPath||u.RawPath!=""||
        u.RawQuery!=""||u.ForceQuery||u.Fragment!=""||u.User!=nil||serverName==""||
        roots==nil||len(certificate.Certificate)==0||certificate.PrivateKey==nil||timeout<=0{
        return nil,errors.New("sender: explicit HTTPS endpoint, trust, identity and timeout required")
    }
    tr:=&http.Transport{DialContext:dial,TLSClientConfig:&tls.Config{MinVersion:tls.VersionTLS13,
        ServerName:serverName,RootCAs:roots.Clone(),Certificates:[]tls.Certificate{certificate}},
        MaxIdleConns:8,MaxIdleConnsPerHost:8,IdleConnTimeout:60*time.Second}
    var expires time.Time
    if policy!=nil{
        leaf,e:=x509.ParseCertificate(certificate.Certificate[0]);if e!=nil{return nil,e}
        expires=policy.ExpiresAt();if leaf.NotAfter.Before(expires){expires=leaf.NotAfter}
        if !time.Now().Before(expires){return nil,ErrRevocation}
        tr.DialTLSContext=verifiedTLSDialWith(tr.TLSClientConfig,policy,expires,timeout,dial)
        // The custom dialer negotiates HTTP/1.1 only. Reuse remains within
        // the lifetime of a verified certificate/CRL generation.
        tr.MaxIdleConns=16;tr.MaxIdleConnsPerHost=16
    }
    return &Client{endpoint:u.String(),expires:expires,http:&http.Client{Transport:tr,Timeout:timeout,
        CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}},nil
}
func(c *Client) CloseIdleConnections(){if c!=nil&&c.http!=nil{c.http.CloseIdleConnections()}}

// Deliver reuses the exact staged encoded bytes, not a newly sealed batch.
// A successful return is receiver custody ONLY, not SQL/B completion.
// The caller must persist the receipt durably before releasing custody.
func(c *Client) Deliver(ctx context.Context,d Descriptor,encoded []byte)(Receipt,error){
    var zero Receipt
    if c==nil||c.http==nil||ctx==nil{return zero,errors.New("sender: delivery requires client and context")}
    if !c.expires.IsZero(){
        if !time.Now().Before(c.expires){return zero,ErrRevocation}
        var cancel context.CancelFunc
        ctx,cancel=context.WithDeadline(ctx,c.expires);defer cancel()
    }
    if !supported(d.Stream,d.SchemaVersion){return zero,errors.New("sender: stream not admitted for network delivery")}
    if d.SchemaVersion==CandidateObservationVersion&&d.Stream=="observations"{return zero,errors.New("sender: V7 network delivery not enabled")}
    if e:=d.validate();e!=nil{return zero,e}
    if len(encoded)!=d.EncodedBytes||digest(encoded)!=d.EncodedSHA256{return zero,errors.New("sender: staged bytes changed")}
    req,e:=http.NewRequestWithContext(ctx,http.MethodPost,c.endpoint,bytes.NewReader(encoded))
    if e!=nil{return zero,e}
    req.Header.Set("Content-Type","application/x-ndjson")
    req.Header.Set("Content-Encoding",d.Encoding)
    req.Header.Set("X-Pathfinder-Sensor-ID",d.SensorID)
    req.Header.Set("X-Pathfinder-Stream",d.Stream)
    req.Header.Set("X-Pathfinder-Schema-Version",d.SchemaVersion)
    req.Header.Set("X-Pathfinder-Batch-ID",d.BatchID)
    resp,e:=c.http.Do(req);if e!=nil{return zero,e};defer resp.Body.Close()
    if resp.StatusCode==http.StatusConflict{return zero,ErrConflict}
    if resp.StatusCode!=http.StatusCreated&&resp.StatusCode!=http.StatusOK{return zero,fmt.Errorf("sender: receiver HTTP status %d",resp.StatusCode)}
    raw,e:=io.ReadAll(io.LimitReader(resp.Body,maxReceiptBytes+1))
    if e!=nil{return zero,e}
    if len(raw)>maxReceiptBytes{return zero,ErrReceipt}
    r,e:=decodeReceipt(raw)
    if e!=nil{return zero,ErrReceipt}
    expected:=Receipt{SensorID:d.SensorID,Stream:d.Stream,BatchID:d.BatchID,
        SHA256:d.PayloadSHA256,RecordCount:d.RecordCount,AlreadyPreserved:resp.StatusCode==http.StatusOK}
    status:="preserved";if expected.AlreadyPreserved{status="already_preserved"}
    if r.Indexed||r.Status!=status||r.Receipt!=expected{return zero,ErrReceipt}
    return r.Receipt,nil
}

// exactObject rejects unknown, missing, duplicated and null members.
// JSON's ordinary struct decoder accepts duplicate keys and zero-valued
// missing booleans; neither is acceptable at a custody release boundary.
func exactObject(raw []byte,names ...string)(map[string]json.RawMessage,error){
    allowed:=make(map[string]bool,len(names))
    for _,name:=range names{allowed[name]=true}
    dec:=json.NewDecoder(bytes.NewReader(raw))
    tok,err:=dec.Token()
    if err!=nil||tok!=json.Delim('{'){return nil,ErrReceipt}
    fields:=make(map[string]json.RawMessage,len(names))
    for dec.More(){
        tok,err=dec.Token();if err!=nil{return nil,ErrReceipt}
        key,ok:=tok.(string)
        if !ok||!allowed[key]||fields[key]!=nil{return nil,ErrReceipt}
        var value json.RawMessage
        if err=dec.Decode(&value);err!=nil||bytes.Equal(bytes.TrimSpace(value),[]byte("null")){return nil,ErrReceipt}
        fields[key]=value
    }
    tok,err=dec.Token()
    if err!=nil||tok!=json.Delim('}')||len(fields)!=len(names){return nil,ErrReceipt}
    var extra any
    if err=dec.Decode(&extra);err!=io.EOF{return nil,ErrReceipt}
    return fields,nil
}
func decodeReceipt(raw []byte)(response,error){
    var r response
    fields,err:=exactObject(raw,"status","receipt","indexed")
    if err!=nil{return r,err}
    if _,err=exactObject(fields["receipt"],"sensor_id","stream","batch_id","sha256","record_count","already_preserved");err!=nil{return r,err}
    if err=json.Unmarshal(raw,&r);err!=nil{return response{},ErrReceipt}
    return r,nil
}
