package sensorreceiver

import (
 "context"
 "crypto/tls"
 "crypto/x509"
 "errors"
 "io"
 "net/http"
 "net/url"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/revocation"
)

type ClientCRLSource struct{url string;client *http.Client}
func NewClientCRLSource(rawURL string,caPEM []byte)(*ClientCRLSource,error){
 u,err:=url.Parse(rawURL)
 if err!=nil||u.Scheme!="https"||u.Hostname()==""||u.Path==""||u.User!=nil||u.Fragment!=""||u.RawQuery!=""||u.ForceQuery{return nil,errors.New("invalid HTTPS CRL source")}
 certs,err:=revocation.ParseCABundle(caPEM);if err!=nil{return nil,err}
 roots:=x509.NewCertPool();for _,c:=range certs{roots.AddCert(c)}
 tr:=&http.Transport{TLSClientConfig:&tls.Config{MinVersion:tls.VersionTLS13,RootCAs:roots,ServerName:u.Hostname()},DisableCompression:true,DisableKeepAlives:true}
 return &ClientCRLSource{url:u.String(),client:&http.Client{Transport:tr,Timeout:15*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}},nil
}
func(s *ClientCRLSource) fetch(ctx context.Context)([]byte,error){
 req,err:=http.NewRequestWithContext(ctx,http.MethodGet,s.url,nil);if err!=nil{return nil,err}
 req.Header.Set("Accept","application/x-pem-file")
 resp,err:=s.client.Do(req);if err!=nil{return nil,err};defer resp.Body.Close()
 if resp.StatusCode!=http.StatusOK||resp.ContentLength>maxClientCRLBytes||resp.Header.Get("Content-Encoding")!=""{return nil,errors.New("CRL response rejected")}
 raw,err:=io.ReadAll(io.LimitReader(resp.Body,maxClientCRLBytes+1))
 if err!=nil||len(raw)==0||len(raw)>maxClientCRLBytes{return nil,errors.New("CRL response size rejected")}
 return raw,nil
}
