// Package revocation validates complete direct issuer CRLs for transport peers.
package revocation

import (
 "bytes"
 "crypto/tls"
 "crypto/x509"
 "encoding/pem"
 "errors"
 "fmt"
 "time"
)

var ErrRevocation=errors.New("transport: peer revocation proof unavailable or rejected")

// RevocationPolicy is an immutable set of complete, direct issuer CRLs.
// Scoped, indirect and delta CRLs are deliberately unsupported. Normal
// TLS chain, EKU and hostname validation remains mandatory.
type RevocationPolicy struct{
 lists []*x509.RevocationList
 expires time.Time
}
func ParseRevocationPolicy(raw []byte,now time.Time)(*RevocationPolicy,error){return parseRevocationPolicy(raw,now,false)}
// ParseHistoricalRevocationPolicy is for rollback comparisons only. An
// expired signed checkpoint must never be used to authenticate delivery.
func ParseHistoricalRevocationPolicy(raw []byte)(*RevocationPolicy,error){return parseRevocationPolicy(raw,time.Time{},true)}
func parseRevocationPolicy(raw []byte,now time.Time,historical bool)(*RevocationPolicy,error){
 p:=&RevocationPolicy{}
 for len(bytes.TrimSpace(raw))>0{
  raw=bytes.TrimSpace(raw)
  if !bytes.HasPrefix(raw,[]byte("-----BEGIN X509 CRL-----")){return nil,ErrRevocation}
  block,rest:=pem.Decode(raw)
  if block==nil||block.Type!="X509 CRL"||len(block.Headers)!=0{return nil,ErrRevocation}
  list,err:=x509.ParseRevocationList(block.Bytes);if err!=nil{return nil,ErrRevocation}
  if list.Number==nil||list.Number.Sign()<0||len(list.AuthorityKeyId)==0||
   list.ThisUpdate.IsZero()||!list.NextUpdate.After(list.ThisUpdate)||!historical&&(list.ThisUpdate.After(now)||!list.NextUpdate.After(now)){
   return nil,ErrRevocation
  }
  for _,ext:=range list.Extensions{
   switch ext.Id.String(){
   case "2.5.29.20","2.5.29.35": // CRL number, authority key identifier
   default:return nil,fmt.Errorf("%w: unsupported CRL extension %s",ErrRevocation,ext.Id)
   }
  }
  for _,entry:=range list.RevokedCertificateEntries{
   if entry.SerialNumber==nil||entry.SerialNumber.Sign()<=0||entry.ReasonCode==8{return nil,ErrRevocation}
   for _,ext:=range entry.Extensions{
    // Reason and invalidity date are compatible with complete direct CRLs.
    if ext.Id.String()!="2.5.29.21"&&ext.Id.String()!="2.5.29.24"{return nil,ErrRevocation}
   }
  }
  for _,prior:=range p.lists{
   if bytes.Equal(prior.RawIssuer,list.RawIssuer)&&bytes.Equal(prior.AuthorityKeyId,list.AuthorityKeyId){return nil,ErrRevocation}
  }
  p.lists=append(p.lists,list)
  if p.expires.IsZero()||list.NextUpdate.Before(p.expires){p.expires=list.NextUpdate}
  if len(p.lists)>32{return nil,ErrRevocation}
  raw=rest
 }
 if len(p.lists)==0{return nil,ErrRevocation}
 return p,nil
}
func(p *RevocationPolicy) ExpiresAt()time.Time{return p.expires}

// AdvancesFrom prevents rollback against the previously observed in-memory
// issuer high-water mark. A restart still requires trusted provisioning;
// this is not a persistent anti-rollback database.
func(p *RevocationPolicy) AdvancesFrom(previous *RevocationPolicy)error{
 if previous==nil{return nil}
 for _,old:=range previous.lists{
  found:=false
  for _,next:=range p.lists{
   if !bytes.Equal(old.RawIssuer,next.RawIssuer)||!bytes.Equal(old.AuthorityKeyId,next.AuthorityKeyId){continue}
   found=true
   cmp:=next.Number.Cmp(old.Number)
   if cmp<0||next.ThisUpdate.Before(old.ThisUpdate)||cmp==0&&!bytes.Equal(old.Raw,next.Raw){return ErrRevocation}
  }
  if !found{return ErrRevocation}
 }
 return nil
}
func(p *RevocationPolicy) VerifyConnection(state tls.ConnectionState,now time.Time)error{
 if p==nil||!now.Before(p.expires)||len(state.VerifiedChains)==0{return ErrRevocation}
 for _,chain:=range state.VerifiedChains{
  // Require a separately issued leaf. The configured trust anchor is
  // trusted by policy and does not require its own self-issued CRL.
  if len(chain)<2{continue}
  valid:=true
  for i:=0;i<len(chain)-1;i++{
   cert,issuer:=chain[i],chain[i+1]
   var list *x509.RevocationList
   for _,candidate:=range p.lists{
    if bytes.Equal(candidate.RawIssuer,issuer.RawSubject)&&bytes.Equal(candidate.AuthorityKeyId,issuer.SubjectKeyId){list=candidate;break}
   }
   if list==nil||list.ThisUpdate.After(now)||!now.Before(list.NextUpdate)||list.CheckSignatureFrom(issuer)!=nil{valid=false;break}
   for _,entry:=range list.RevokedCertificateEntries{
    if cert.SerialNumber.Cmp(entry.SerialNumber)==0{valid=false;break}
   }
   if !valid{break}
  }
  if valid{return nil}
 }
 return ErrRevocation
}

// ParseCABundle accepts only explicit CA certificates; intermediate material
// is never inserted into the TLS trust-anchor pool.
func ParseCABundle(raw []byte)([]*x509.Certificate,error){
 var certs []*x509.Certificate
 for len(bytes.TrimSpace(raw))>0{
  raw=bytes.TrimSpace(raw)
  if !bytes.HasPrefix(raw,[]byte("-----BEGIN CERTIFICATE-----")){return nil,ErrRevocation}
  block,rest:=pem.Decode(raw)
  if block==nil||block.Type!="CERTIFICATE"||len(block.Headers)!=0{return nil,ErrRevocation}
  cert,err:=x509.ParseCertificate(block.Bytes)
  if err!=nil||!cert.IsCA||!cert.BasicConstraintsValid{return nil,ErrRevocation}
  certs=append(certs,cert);raw=rest
  if len(certs)>32{return nil,ErrRevocation}
 }
 if len(certs)==0{return nil,ErrRevocation}
 return certs,nil
}
func(p *RevocationPolicy) VerifyIssuerSignatures(caPEM []byte)error{
 return p.VerifyIssuerChains(caPEM,nil)
}
// VerifyIssuerChains authenticates each CRL against a configured root or
// an explicitly supplied intermediate that chains to a root at issuance.
// Historical signed CRLs remain comparable after their expiry. TLS still
// independently validates the live server chain and all non-anchor serials.
func(p *RevocationPolicy) VerifyIssuerChains(rootPEM,intermediatePEM []byte)error{
 roots,err:=ParseCABundle(rootPEM);if err!=nil{return err}
 rootPool,interPool:=x509.NewCertPool(),x509.NewCertPool()
 for _,cert:=range roots{rootPool.AddCert(cert)}
 issuers:=append([]*x509.Certificate(nil),roots...)
 if len(intermediatePEM)>0{
  inter,err:=ParseCABundle(intermediatePEM);if err!=nil{return err}
  for _,cert:=range inter{interPool.AddCert(cert)}
  issuers=append(issuers,inter...)
 }
 for _,list:=range p.lists{
  valid:=false
  for _,issuer:=range issuers{
   if !bytes.Equal(list.RawIssuer,issuer.RawSubject)||!bytes.Equal(list.AuthorityKeyId,issuer.SubjectKeyId)||
    issuer.KeyUsage&x509.KeyUsageCRLSign==0||list.CheckSignatureFrom(issuer)!=nil{continue}
   if _,err=issuer.Verify(x509.VerifyOptions{Roots:rootPool,Intermediates:interPool,CurrentTime:list.ThisUpdate,KeyUsages:[]x509.ExtKeyUsage{x509.ExtKeyUsageAny}});err==nil{valid=true;break}
  }
  if !valid{return ErrRevocation}
 }
 return nil
}
