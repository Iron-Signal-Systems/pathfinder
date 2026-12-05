package sender

import(
 "crypto/ecdsa"
 "crypto/elliptic"
 "crypto/rand"
 "crypto/x509"
 "crypto/x509/pkix"
 "encoding/pem"
 "math/big"
 "testing"
 "time"
)
func TestCRLIssuerChainWithoutIntermediateTrustPromotion(t *testing.T){
 now:=time.Now().UTC().Truncate(time.Second)
 issue:=func(n int64,parent *x509.Certificate,signer *ecdsa.PrivateKey)(*x509.Certificate,*ecdsa.PrivateKey,[]byte){
  t.Helper()
  key,err:=ecdsa.GenerateKey(elliptic.P256(),rand.Reader);if err!=nil{t.Fatal(err)}
  cert:=&x509.Certificate{SerialNumber:big.NewInt(n),Subject:pkix.Name{CommonName:big.NewInt(n).String()},SubjectKeyId:[]byte{byte(n)},IsCA:true,BasicConstraintsValid:true,KeyUsage:x509.KeyUsageCertSign|x509.KeyUsageCRLSign,NotBefore:now.Add(-time.Hour),NotAfter:now.Add(time.Hour)}
  if parent==nil{parent=cert;signer=key}
  der,err:=x509.CreateCertificate(rand.Reader,cert,parent,&key.PublicKey,signer);if err!=nil{t.Fatal(err)}
  cert,err=x509.ParseCertificate(der);if err!=nil{t.Fatal(err)}
  return cert,key,pem.EncodeToMemory(&pem.Block{Type:"CERTIFICATE",Bytes:der})
 }
 root,rk,rpem:=issue(1,nil,nil)
 inter,ik,ipem:=issue(2,root,rk)
 _,_,wrong:=issue(3,nil,nil)
 makeCRL:=func(issuer *x509.Certificate,key *ecdsa.PrivateKey)[]byte{
  der,err:=x509.CreateRevocationList(rand.Reader,&x509.RevocationList{Number:big.NewInt(1),ThisUpdate:now.Add(-time.Minute),NextUpdate:now.Add(time.Hour)},issuer,key);if err!=nil{t.Fatal(err)}
  return pem.EncodeToMemory(&pem.Block{Type:"X509 CRL",Bytes:der})
 }
 p,err:=ParseRevocationPolicy(append(makeCRL(root,rk),makeCRL(inter,ik)...),now);if err!=nil{t.Fatal(err)}
 if err=p.VerifyIssuerChains(rpem,ipem);err!=nil{t.Fatal(err)}
 if err=p.VerifyIssuerChains(rpem,nil);err==nil{t.Fatal("missing intermediate accepted")}
 if err=p.VerifyIssuerChains(wrong,ipem);err==nil{t.Fatal("untrusted intermediate accepted")}
}
