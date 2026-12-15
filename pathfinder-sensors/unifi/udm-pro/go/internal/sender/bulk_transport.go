package sender

import(
 "context"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net/http"
 "net/url"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
)

// Only authenticated receiver status and recognized protocol codes enter
// telemetry. Never expose arbitrary response text, URLs, or evidence.
type bulkReceiverError struct{status int;code string}
func(e *bulkReceiverError)Error()string{return e.class()}
func(e *bulkReceiverError)class()string{
 if e.code==""{return fmt.Sprintf("receiver_http_%d",e.status)}
 return fmt.Sprintf("receiver_http_%d_%s",e.status,e.code)
}
func(e *bulkReceiverError)containerRejected()bool{
 switch e.status{
 case 400:return e.code=="invalid_bulk_manifest"
 case 413:return e.code=="bulk_size_limit"
 case 415:return e.code=="unsupported_bulk_media"
 case 422:return e.code=="invalid_bulk_member"||e.code=="wireless_admission_disabled"
 }
 return false
}
func readBulkReceiverError(resp *http.Response)*bulkReceiverError{
 e:=&bulkReceiverError{status:resp.StatusCode}
 raw,err:=io.ReadAll(io.LimitReader(resp.Body,1025))
 if err!=nil||len(raw)>1024{return e}
 f,err:=exactObject(raw,"status","code");if err!=nil{return e}
 var status,code string
 if json.Unmarshal(f["status"],&status)!=nil||json.Unmarshal(f["code"],&code)!=nil||status!="rejected"{return e}
 switch code{
 case "invalid_bulk_manifest","bulk_size_limit","unsupported_bulk_media","invalid_bulk_member","wireless_admission_disabled","unauthorized","client_revocation_rejected","sensor_identity_mismatch","receiver_busy","bulk_preserve_failed","bulk_receipt_mismatch","batch_conflict":
  e.code=code
 }
 return e
}
type BulkDeliveryTransport interface{
 DeliverBulk(context.Context,bulk.Plan,func(bulk.Descriptor)(io.ReadCloser,error))(bulk.Response,error)
}

// DeliverBulk streams original compressed bytes with the same authenticated
// HTTPS client, explicit trust, certificate lifetime and revocation policy.
// No fallback to individual POSTs and no full-container allocation.
func(c *Client) DeliverBulk(ctx context.Context,p bulk.Plan,open func(bulk.Descriptor)(io.ReadCloser,error))(bulk.Response,error){
 if open==nil{return bulk.Response{},errors.New("sender: missing bulk member source")}
 pr,pw:=io.Pipe()
 done:=make(chan error,1)
 go func(){
  _,err:=bulk.Write(pw,p.Manifest,bulk.MaxWireBytes,open)
  _=pw.CloseWithError(err);done<-err
 }()
 response,err:=c.deliverBulkBody(ctx,p,pr)
 // Always release the writer, including when a request was rejected
 // before reading. A local streaming error cannot authorize settlement.
 _=pr.Close()
 written:=<-done
 if err!=nil{return bulk.Response{},err}
 if written!=nil{return bulk.Response{},written}
 return response,nil
}

// BulkContainerTransport accepts an already framed immutable container.
// The open callback must validate its manifest and exact physical length
// against p before yielding a new reader. The receiver independently
// validates every encoded and raw digest before issuing its exact receipt.
type BulkContainerTransport interface{
 DeliverBulkBody(context.Context,bulk.Plan,func()(io.ReadCloser,error))(bulk.Response,error)
}

func(c *Client) DeliverBulkBody(ctx context.Context,p bulk.Plan,open func()(io.ReadCloser,error))(bulk.Response,error){
 if open==nil{return bulk.Response{},errors.New("sender: missing durable container source")}
 body,err:=open();if err!=nil{return bulk.Response{},err}
 if body==nil{return bulk.Response{},errors.New("sender: missing durable container body")}
 defer body.Close()
 return c.deliverBulkBody(ctx,p,body)
}

// Shared authentication, framing headers and exact response validation.
// The durable-container route passes an os.File straight to net/http:
// no pipe, per-member opens, rebuilding the manifest or recompression.
func(c *Client) deliverBulkBody(ctx context.Context,p bulk.Plan,body io.ReadCloser)(bulk.Response,error){
 var zero bulk.Response
 if c==nil||c.http==nil||ctx==nil||body==nil{return zero,errors.New("sender: bulk delivery requires client, context and source")}
 for _,m:=range p.Manifest.Members{
  if !supported(m.Stream,m.SchemaVersion)&&!(c.wirelessAdmission&&wirelessLocal(m.Stream,m.SchemaVersion)){return zero,errors.New("sender: stream not admitted for bulk delivery")}
  if m.Stream!="observations"{continue}
  if c.bulkObservationVersion!=""&&m.SchemaVersion!=c.bulkObservationVersion{return zero,errors.New("sender: bulk observation schema differs from configured version")}
  if m.SchemaVersion==CandidateObservationVersion&&c.bulkObservationVersion!=CandidateObservationVersion{return zero,errors.New("sender: V7 network delivery not enabled")}
 }
 check,err:=bulk.BuildPlan(p.Manifest,bulk.MaxWireBytes)
 if err!=nil||check.ID!=p.ID||check.WireBytes!=p.WireBytes{return zero,ErrReceipt}
 if !c.expires.IsZero(){
  if !time.Now().Before(c.expires){return zero,ErrRevocation}
  var cancel context.CancelFunc
  ctx,cancel=context.WithDeadline(ctx,c.expires);defer cancel()
 }
 u,err:=url.Parse(c.endpoint);if err!=nil{return zero,err}
 u.Path=bulk.Path
 req,err:=http.NewRequestWithContext(ctx,http.MethodPost,u.String(),body)
 if err!=nil{return zero,err}
 req.ContentLength=p.WireBytes
 req.Header.Set("Content-Type",bulk.MediaType)
 req.Header.Set("X-Pathfinder-Sensor-ID",p.Manifest.Members[0].SensorID)
 req.Header.Set("X-Pathfinder-Manifest-SHA256",p.ID)
 req.Header.Set("Expect","100-continue")
 resp,err:=c.http.Do(req)
 if err!=nil{return zero,err}
 defer resp.Body.Close()
 if resp.StatusCode==http.StatusConflict{return zero,ErrConflict}
 if resp.StatusCode!=http.StatusCreated{return zero,readBulkReceiverError(resp)}
 raw,err:=io.ReadAll(io.LimitReader(resp.Body,bulk.MaxResponseBytes+1))
 if err!=nil{return zero,err}
 if len(raw)>bulk.MaxResponseBytes{return zero,ErrReceipt}
 fields,err:=exactObject(raw,"status","manifest_sha256","indexed","receipts")
 if err!=nil{return zero,ErrReceipt}
 var receipts []json.RawMessage
 if err=json.Unmarshal(fields["receipts"],&receipts);err!=nil||len(receipts)!=len(p.Manifest.Members){return zero,ErrReceipt}
 for _,r:=range receipts{
  if _,err=exactObject(r,"sensor_id","stream","batch_id","sha256","record_count","already_preserved");err!=nil{return zero,ErrReceipt}
 }
 var result bulk.Response
 if err=json.Unmarshal(raw,&result);err!=nil{return zero,ErrReceipt}
 if err=bulk.ValidateResponse(p,result);err!=nil{return zero,ErrReceipt}
 return result,nil
}
