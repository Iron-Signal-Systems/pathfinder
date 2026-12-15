//go:build linux || freebsd || darwin

package main

import(
 "context"
 "crypto/sha256"
 "crypto/tls"
 "crypto/x509"
 "errors"
 "io"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
 "os"
 "sync"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/sender"
)

type credentialGeneration struct{
 client *sender.Client
 policy *sender.RevocationPolicy
 certHash,caHash,crlHash [32]byte
 caPEM,crlPEM,intermediatePEM []byte
 intermediateHash [32]byte
 expiry time.Time
 ctx context.Context
 cancel context.CancelFunc
}
type credentialStatus struct{
 State string `json:"state"`
 LastCheckedAt time.Time `json:"last_checked_at"`
 ClientExpiresAt *time.Time `json:"client_expires_at,omitempty"`
 CRLExpiresAt *time.Time `json:"crl_expires_at,omitempty"`
 ExpiryWarning bool `json:"expiry_warning"`
 Generation uint64 `json:"generation"`
 CRLSourceState string `json:"crl_source_state"`
 CRLSourceCheckedAt *time.Time `json:"crl_source_checked_at,omitempty"`
}
// credentialManager revalidates explicit credential files at the service
// health interval. Invalid replacement suspends delivery, not collection
// or staging. An existing generation is cancelled on change/failure.
type credentialManager struct{
 config Config
 mu sync.RWMutex
 current *credentialGeneration
 previousPolicy *sender.RevocationPolicy
 trustHash,intermediateHash [32]byte
 initialized bool
 generation uint64
 checked time.Time
 checkOnly bool
 sourceState string
 sourceChecked time.Time
}
func loadGeneration(c Config,override []byte)(*credentialGeneration,error){
 certPEM,err:=readCredential(c.Certificate,false);if err!=nil{return nil,err}
 keyPEM,err:=readCredential(c.PrivateKey,true);if err!=nil{return nil,err}
 defer clear(keyPEM)
 cert,err:=tls.X509KeyPair(certPEM,keyPEM);if err!=nil{return nil,errors.New("sender client certificate/key mismatch or invalid")}
 leaf,err:=x509.ParseCertificate(cert.Certificate[0]);if err!=nil{return nil,err}
 now:=time.Now()
 if err=validateLeaf(leaf,c.ClientURI,now);err!=nil{return nil,err}
 cert.Leaf=leaf
 ca,err:=readCredential(c.TrustCA,false);if err!=nil{return nil,err}
 roots:=x509.NewCertPool()
 if !roots.AppendCertsFromPEM(ca){return nil,errors.New("invalid explicit receiver CA trust")}
 crl:=override
 if crl==nil{crl,err=readCredential(c.ReceiverCRL,false);if err!=nil{return nil,err}}
 policy,err:=sender.ParseRevocationPolicy(crl,now);if err!=nil{return nil,err}
 var intermediate []byte
 if c.ReceiverIntermediates!=""{intermediate,err=readCredential(c.ReceiverIntermediates,false);if err!=nil{return nil,err}}
 if err=policy.VerifyIssuerChains(ca,intermediate);err!=nil{return nil,err}
 client,err:=sender.NewVersionedBulkClient(c.Endpoint,c.ServerName,roots,cert,secs(c.TimeoutSeconds),policy,c.egress(),c.observationVersion(),c.WirelessAdmission);if err!=nil{return nil,err}
 ctx,cancel:=context.WithCancel(context.Background())
 return &credentialGeneration{client:client,policy:policy,certHash:sha256.Sum256(certPEM),caHash:sha256.Sum256(ca),crlHash:sha256.Sum256(crl),expiry:leaf.NotAfter,ctx:ctx,cancel:cancel,caPEM:ca,crlPEM:crl,intermediatePEM:intermediate,intermediateHash:sha256.Sum256(intermediate)},nil
}
func(g *credentialGeneration) close(){
 if g!=nil{g.cancel();g.client.CloseIdleConnections()}
}
func(m *credentialManager) refresh()error{
 // A provisioned checkpoint is the accepted cache in acquisition mode.
 // Never fall back to an older bootstrap file if a checkpoint exists.
 var raw []byte
 if m.config.CRLSourceURL!=""{
  if _,err:=os.Lstat(m.config.CRLCheckpoint);err==nil{
   b,e:=readCredential(m.config.CRLCheckpoint,true);if e!=nil{m.suspend();return e};raw=b
  }else if !errors.Is(err,os.ErrNotExist){m.suspend();return err}
 }
 return m.refreshCandidate(raw,false)
}
func(m *credentialManager) suspend(){m.mu.Lock();defer m.mu.Unlock();m.checked=time.Now().UTC();m.current.close();m.current=nil}
func(m *credentialManager) refreshCandidate(raw []byte,remote bool)error{
 next,err:=loadGeneration(m.config,raw)
 m.mu.Lock();defer m.mu.Unlock()
 m.checked=time.Now().UTC()
 if err==nil&&m.initialized&&(next.caHash!=m.trustHash||next.intermediateHash!=m.intermediateHash){err=errors.New("sender trust anchor changes require controlled restart")}
 if err==nil{err=next.policy.AdvancesFrom(m.previousPolicy)}
 checkpointFailed:=false
 if err==nil{err=checkpointCRL(m.config.CRLCheckpoint,next,m.checkOnly);checkpointFailed=err!=nil}
 if err!=nil{
  // Remember authenticated advancing material even if the persistent
  // write fails. Do not resume with the older cached generation on the
  // next local refresh. A process restart still depends on durable state.
  if checkpointFailed{m.previousPolicy=next.policy}
  next.close()
  // An untrusted or unavailable download does not invalidate an already
  // accepted signed generation. Local validation/expiry still fails closed.
  if !remote||checkpointFailed{m.current.close();m.current=nil}
  return err
 }
 if m.current!=nil&&next.certHash==m.current.certHash&&next.caHash==m.current.caHash&&next.crlHash==m.current.crlHash{
  next.close();return nil
 }
 m.current.close()
 m.current=next;m.previousPolicy=next.policy;m.trustHash=next.caHash;m.intermediateHash=next.intermediateHash;m.initialized=true;m.generation++
 return nil
}
func(m *credentialManager) Deliver(ctx context.Context,d sender.Descriptor,b []byte)(sender.Receipt,error){
 m.mu.RLock();g:=m.current;m.mu.RUnlock()
 if g==nil||g.ctx.Err()!=nil{return sender.Receipt{},sender.ErrRevocation}
 delivery,cancel:=context.WithCancel(ctx);defer cancel()
 stop:=context.AfterFunc(g.ctx,cancel);defer stop()
 if g.ctx.Err()!=nil{return sender.Receipt{},sender.ErrRevocation}
 receipt,err:=g.client.Deliver(delivery,d,b)
 // A generation invalidated during delivery cannot authorize local
 // reclamation; an already preserved batch is safely replayable.
 if g.ctx.Err()!=nil{return sender.Receipt{},sender.ErrRevocation}
 return receipt,err
}
func(m *credentialManager) status()credentialStatus{
 m.mu.RLock();defer m.mu.RUnlock()
 st:=credentialStatus{State:"delivery_suspended",LastCheckedAt:m.checked,Generation:m.generation,CRLSourceState:m.sourceState}
 if st.CRLSourceState==""{st.CRLSourceState="not_configured";if m.config.CRLSourceURL!=""{st.CRLSourceState="not_checked"}}
 if !m.sourceChecked.IsZero(){t:=m.sourceChecked;st.CRLSourceCheckedAt=&t}
 if g:=m.current;g!=nil{
  expiry,crl:=g.expiry.UTC(),g.policy.ExpiresAt().UTC()
  st.ClientExpiresAt=&expiry;st.CRLExpiresAt=&crl
  st.ExpiryWarning=time.Until(expiry)<=30*24*time.Hour||time.Until(crl)<=24*time.Hour
  if time.Now().Before(expiry)&&time.Now().Before(crl){st.State="local_credentials_current"}
 }
 return st
}
func(m *credentialManager) Close(){
 m.mu.Lock();defer m.mu.Unlock()
 m.current.close();m.current=nil
}

func(m *credentialManager) DeliverBulk(ctx context.Context,p bulk.Plan,open func(bulk.Descriptor)(io.ReadCloser,error))(bulk.Response,error){
 m.mu.RLock();g:=m.current;m.mu.RUnlock()
 if g==nil||g.ctx.Err()!=nil{return bulk.Response{},sender.ErrRevocation}
 delivery,cancel:=context.WithCancel(ctx);defer cancel()
 stop:=context.AfterFunc(g.ctx,cancel);defer stop()
 if g.ctx.Err()!=nil{return bulk.Response{},sender.ErrRevocation}
 response,err:=g.client.DeliverBulk(delivery,p,open)
 if g.ctx.Err()!=nil{return bulk.Response{},sender.ErrRevocation}
 return response,err
}

func(m *credentialManager) DeliverBulkBody(ctx context.Context,p bulk.Plan,open func()(io.ReadCloser,error))(bulk.Response,error){
 m.mu.RLock();g:=m.current;m.mu.RUnlock()
 if g==nil||g.ctx.Err()!=nil{return bulk.Response{},sender.ErrRevocation}
 delivery,cancel:=context.WithCancel(ctx);defer cancel()
 stop:=context.AfterFunc(g.ctx,cancel);defer stop()
 if g.ctx.Err()!=nil{return bulk.Response{},sender.ErrRevocation}
 response,err:=g.client.DeliverBulkBody(delivery,p,open)
 if g.ctx.Err()!=nil{return bulk.Response{},sender.ErrRevocation}
 return response,err
}
