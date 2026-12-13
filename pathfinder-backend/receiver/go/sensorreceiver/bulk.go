package sensorreceiver

import(
 "context"
 "encoding/json"
 "errors"
 "io"
 "log"
 "mime"
 "net/http"
 "strings"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
)
type bulkCustody interface{
 PreserveBulkScheduled(context.Context,io.Reader,bulk.Plan,sensoringest.BulkMemberAdmission)([]sensoringest.CustodyReceipt,error)
}
// EnableBulk is called only during isolated listener initialization,
// before any requests. Legacy storage cannot silently accept bulk.
func(h *Handler) EnableBulk(limit int64)error{
 if limit<1||limit>bulk.MaxWireBytes{return errors.New("receiver: invalid bulk limit")}
 if _,ok:=h.custody.(bulkCustody);!ok{return errors.New("receiver: bulk requires READY custody")}
 h.bulkLimit=limit
 return nil
}
func(h *Handler) serveBulk(w http.ResponseWriter,r *http.Request,sensorID string){
 mt,_,err:=mime.ParseMediaType(r.Header.Get("Content-Type"))
 if err!=nil||mt!=bulk.MediaType||strings.TrimSpace(r.Header.Get("Content-Encoding"))!=""{replyError(w,http.StatusUnsupportedMediaType,"unsupported_bulk_media");return}
 if r.ContentLength<1||r.ContentLength>h.bulkLimit{replyError(w,http.StatusRequestEntityTooLarge,"bulk_size_limit");return}
 body:=http.MaxBytesReader(w,r.Body,h.bulkLimit);defer body.Close()
 p,err:=bulk.ReadManifest(body,h.bulkLimit)
 if err!=nil||p.WireBytes!=r.ContentLength||r.Header.Get("X-Pathfinder-Manifest-SHA256")!=p.ID{replyError(w,http.StatusBadRequest,"invalid_bulk_manifest");return}
 if p.Manifest.Members[0].SensorID!=sensorID{replyError(w,http.StatusForbidden,"sensor_identity_mismatch");return}
 // Reject the entire mixed manifest before any member reaches custody.
 for _,d:=range p.Manifest.Members{if bulk.IsWirelessStream(d.Stream){gate,ok:=h.custody.(interface{WirelessAdmissionEnabled()bool});if !ok||!gate.WirelessAdmissionEnabled(){replyError(w,http.StatusUnprocessableEntity,"wireless_admission_disabled");return}}}
 store:=h.custody.(bulkCustody)
 receipts,err:=store.PreserveBulkScheduled(r.Context(),body,p,h.admission)
 if err!=nil{
  code,status:="bulk_preserve_failed",http.StatusServiceUnavailable
  switch{
  case errors.Is(err,sensoringest.ErrBatchConflict):code,status="batch_conflict",http.StatusConflict
  case errors.Is(err,sensoringest.ErrInvalidBatch),errors.Is(err,sensoringest.ErrMalformed),errors.Is(err,sensoringest.ErrUnsupported),errors.Is(err,sensoringest.ErrSensorMismatch):code,status="invalid_bulk_member",http.StatusUnprocessableEntity
  }
  // Do not expose raw records, paths or untrusted error strings. The
  // authenticated logical sensor and validated manifest ID identify the rejection.
  log.Printf("PATHFINDER_BULK_REJECT sensor=%q manifest=%s http=%d code=%s",sensorID,p.ID,status,code)
  replyError(w,status,code);return
 }
 response:=bulk.Response{Status:"preserved",ManifestSHA256:p.ID,Receipts:make([]bulk.Receipt,0,len(receipts))}
 for _,v:=range receipts{
  response.Receipts=append(response.Receipts,bulk.Receipt{SensorID:v.SensorID,Stream:string(v.Stream),BatchID:v.BatchID,SHA256:v.SHA256,RecordCount:v.RecordCount,AlreadyPreserved:v.AlreadyPreserved})
 }
 if err=bulk.ValidateResponse(p,response);err!=nil{replyError(w,http.StatusServiceUnavailable,"bulk_receipt_mismatch");return}
 w.Header().Set("Content-Type","application/json")
 w.Header().Set("Cache-Control","no-store")
 w.WriteHeader(http.StatusCreated)
 _=json.NewEncoder(w).Encode(response)
}
