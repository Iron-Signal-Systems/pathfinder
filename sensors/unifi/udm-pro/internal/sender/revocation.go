package sender

import (
 "bytes"
 "crypto/tls"
 "crypto/x509"
 "encoding/pem"
 "errors"
 "fmt"
 "time"
)

var ErrRevocation=errors.New("sender: receiver revocation proof unavailable or rejected")

// RevocationPolicy is an immutable set of complete, direct issuer CRLs.
// Scoped, indirect and delta CRLs are deliberately unsupported. Normal
// TLS chain, EKU and hostname validation remains mandatory.
type RevocationPolicy struct{
 lists []*x509.RevocationList
 expires time.Time
}
func ParseRevocationPolicy(raw []byte,now time.Time)(*RevocationPolicy,error){
 p:=&RevocationPolicy{}
 for len(bytes.TrimSpace(raw))>0{
  raw=bytes.TrimSpace(raw)
  if !bytes.HasPrefix(raw,[]byte("-----BEGIN X509 CRL-----")){return nil,ErrRevocation}
  block,rest:=pem.Decode(raw)
  if block==nil||block.Type!="X509 CRL"||len(block.Headers)!=0{return nil,ErrRevocation}
  list,err:=x509.ParseRevocationList(block.Bytes);if err!=nil{return nil,ErrRevocation}
  if list.Number==nil||list.Number.Sign()<0||len(list.AuthorityKeyId)==0||
   list.ThisUpdate.IsZero()||list.ThisUpdate.After(now)||!list.NextUpdate.After(now)||!list.NextUpdate.After(list.ThisUpdate){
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
