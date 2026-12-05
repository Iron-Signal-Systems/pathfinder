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

 "github.com/Iron-Signal-Systems/pathfinder/wire/bulk"
)

type BulkDeliveryTransport interface{
 DeliverBulk(context.Context,bulk.Plan,func(bulk.Descriptor)(io.ReadCloser,error))(bulk.Response,error)
}

// DeliverBulk streams original compressed bytes with the same authenticated
// HTTPS client, explicit trust, certificate lifetime and revocation policy.
// No fallback to individual POSTs and no full-container allocation.
func(c *Client) DeliverBulk(ctx context.Context,p bulk.Plan,open func(bulk.Descriptor)(io.ReadCloser,error))(bulk.Response,error){
 var zero bulk.Response
 if c==nil||c.http==nil||ctx==nil||open==nil{return zero,errors.New("sender: bulk delivery requires client, context and source")}
 check,err:=bulk.BuildPlan(p.Manifest,bulk.MaxWireBytes)
 if err!=nil||check.ID!=p.ID||check.WireBytes!=p.WireBytes{return zero,ErrReceipt}
 if !c.expires.IsZero(){
  if !time.Now().Before(c.expires){return zero,ErrRevocation}
  var cancel context.CancelFunc
  ctx,cancel=context.WithDeadline(ctx,c.expires);defer cancel()
 }
 u,err:=url.Parse(c.endpoint);if err!=nil{return zero,err}
 u.Path=bulk.Path
 pr,pw:=io.Pipe()
 req,err:=http.NewRequestWithContext(ctx,http.MethodPost,u.String(),pr)
 if err!=nil{pr.Close();pw.Close();return zero,err}
 req.ContentLength=p.WireBytes
 req.Header.Set("Content-Type",bulk.MediaType)
 req.Header.Set("X-Pathfinder-Sensor-ID",p.Manifest.Members[0].SensorID)
 req.Header.Set("X-Pathfinder-Manifest-SHA256",p.ID)
 req.Header.Set("Expect","100-continue")
 done:=make(chan error,1)
 go func(){
  _,err:=bulk.Write(pw,p.Manifest,bulk.MaxWireBytes,open)
  _=pw.CloseWithError(err);done<-err
 }()
 resp,err:=c.http.Do(req)
 // Always release the writer even if the remote rejects before reading.
 _=pr.Close()
 written:=<-done
 if err!=nil{return zero,err}
 defer resp.Body.Close()
 if resp.StatusCode==http.StatusConflict{return zero,ErrConflict}
 if resp.StatusCode!=http.StatusCreated{return zero,fmt.Errorf("sender: bulk receiver HTTP status %d",resp.StatusCode)}
 if written!=nil{return zero,written}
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
