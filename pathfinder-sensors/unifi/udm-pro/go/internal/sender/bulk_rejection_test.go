package sender
import("net/http";"io";"strings";"testing")
func TestBulkRejectionClassification(t *testing.T){
 for _,c:=range []struct{status int;body,cls string;isolated bool}{
 {422,`{"status":"rejected","code":"invalid_bulk_member"}`,"receiver_http_422_invalid_bulk_member",true},
 {401,`{"status":"rejected","code":"client_revocation_rejected"}`,"receiver_http_401_client_revocation_rejected",false},
 {503,`{"status":"rejected","code":"receiver_busy"}`,"receiver_http_503_receiver_busy",false},
 {422,`{"status":"rejected","code":"private detail"}`,"receiver_http_422",false},
 }{
  e:=readBulkReceiverError(&http.Response{StatusCode:c.status,Body:io.NopCloser(strings.NewReader(c.body))})
  if e.class()!=c.cls||e.containerRejected()!=c.isolated{t.Fatal(e,c)}
 }
}
