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
 if resp.StatusCode!=http.StatusCreated{return zero,fmt.Errorf("sender: bulk receiver HTTP status %d",resp.StatusCode)}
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
