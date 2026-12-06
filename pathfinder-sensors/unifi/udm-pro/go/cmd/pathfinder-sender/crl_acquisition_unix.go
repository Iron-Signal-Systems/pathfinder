//go:build linux || freebsd || darwin

package main

import(
 "context"
 "crypto/tls"
 "crypto/x509"
 "errors"
 "io"
 "net/http"
 "net/url"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/sender"
)

const maxCRLDownload=1<<20

// The acquisition endpoint has independent TLS trust. Do not require the
// receiver CRL to reach its own distribution endpoint; downloaded CRLs
// are authenticated by issuer signatures and the persistent checkpoint
// before they can authorize receiver delivery.
func fetchCRL(ctx context.Context,c Config)([]byte,error){
 u,err:=url.Parse(c.CRLSourceURL)
 if err!=nil||u.Scheme!="https"||u.Hostname()==""||u.Path==""||u.User!=nil||u.Fragment!=""||u.RawQuery!=""||u.ForceQuery{return nil,errors.New("invalid CRL source")}
 raw,err:=readCredential(c.CRLSourceCA,false);if err!=nil{return nil,err}
 certs,err:=sender.ParseCABundle(raw);if err!=nil{return nil,err}
 roots:=x509.NewCertPool();for _,cert:=range certs{roots.AddCert(cert)}
 dialer,err:=sender.NewEgressDialer(c.egress());if err!=nil{return nil,err}
 tr:=&http.Transport{DialContext:dialer.DialContext,TLSClientConfig:&tls.Config{MinVersion:tls.VersionTLS13,RootCAs:roots,ServerName:u.Hostname()},DisableCompression:true,DisableKeepAlives:true}
 defer tr.CloseIdleConnections()
 client:=&http.Client{Transport:tr,Timeout:secs(c.TimeoutSeconds),CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
 req,err:=http.NewRequestWithContext(ctx,http.MethodGet,u.String(),nil);if err!=nil{return nil,err}
 req.Header.Set("Accept","application/x-pem-file, application/pem-certificate-chain")
 resp,err:=client.Do(req);if err!=nil{return nil,err};defer resp.Body.Close()
 if resp.StatusCode!=http.StatusOK||resp.ContentLength>maxCRLDownload||resp.Header.Get("Content-Encoding")!=""{return nil,errors.New("CRL source response rejected")}
 b,err:=io.ReadAll(io.LimitReader(resp.Body,maxCRLDownload+1));if err!=nil{return nil,err}
 if len(b)==0||len(b)>maxCRLDownload{return nil,errors.New("invalid CRL download size")}
 return b,nil
}

// Only this loop refreshes credentials after startup. No network I/O in
// the delivery workers, producer loops, or service health callback.
func(m *credentialManager) maintain(ctx context.Context){
 interval:=secs(m.config.HealthSeconds)
 if m.config.CRLSourceURL!=""&&secs(m.config.CRLRefreshSeconds)<interval{interval=secs(m.config.CRLRefreshSeconds)}
 tick:=time.NewTicker(interval);defer tick.Stop()
 var nextFetch time.Time
 for{
  if ctx.Err()!=nil{return}
  _=m.refresh()
  if m.config.CRLSourceURL!=""&&!time.Now().Before(nextFetch){
   raw,err:=fetchCRL(ctx,m.config)
   state:="unavailable"
   if err==nil{
    state="rejected"
    if err=m.refreshCandidate(raw,true);err==nil{state="accepted"}
   }
   m.mu.Lock();m.sourceState=state;m.sourceChecked=time.Now().UTC();m.mu.Unlock()
   nextFetch=time.Now().Add(secs(m.config.CRLRefreshSeconds))
  }
  select{case <-ctx.Done():return;case <-tick.C:}
 }
}
