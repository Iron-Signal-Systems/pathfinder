package sender

import(
 "crypto/ecdsa"
 "crypto/elliptic"
 "crypto/rand"
 "crypto/tls"
 "crypto/x509"
 "crypto/x509/pkix"
 "encoding/pem"
 "math/big"
 "testing"
 "time"
)
func TestRevocationPolicyDirectChainAndRollback(t *testing.T){
 now:=time.Now().UTC().Truncate(time.Second)
 key,err:=ecdsa.GenerateKey(elliptic.P256(),rand.Reader);if err!=nil{t.Fatal(err)}
 ca:=&x509.Certificate{SerialNumber:big.NewInt(1),Subject:pkix.Name{CommonName:"issuer"},SubjectKeyId:[]byte{1,2,3},IsCA:true,BasicConstraintsValid:true,KeyUsage:x509.KeyUsageCertSign|x509.KeyUsageCRLSign,NotBefore:now.Add(-time.Hour),NotAfter:now.Add(time.Hour)}
 der,err:=x509.CreateCertificate(rand.Reader,ca,ca,&key.PublicKey,key);if err!=nil{t.Fatal(err)}
 ca,err=x509.ParseCertificate(der);if err!=nil{t.Fatal(err)}
 leaf:=&x509.Certificate{SerialNumber:big.NewInt(42)}
 state:=tls.ConnectionState{VerifiedChains:[][]*x509.Certificate{{leaf,ca}}}
 makeList:=func(number int64,revoked bool,next time.Time)[]byte{
  t.Helper()
  list:=&x509.RevocationList{Number:big.NewInt(number),ThisUpdate:now.Add(-time.Minute),NextUpdate:next}
  if revoked{list.RevokedCertificateEntries=[]x509.RevocationListEntry{{SerialNumber:leaf.SerialNumber,RevocationTime:now.Add(-time.Minute)}}}
  der,err:=x509.CreateRevocationList(rand.Reader,list,ca,key);if err!=nil{t.Fatal(err)}
  return pem.EncodeToMemory(&pem.Block{Type:"X509 CRL",Bytes:der})
 }
 clean,err:=ParseRevocationPolicy(makeList(1,false,now.Add(time.Hour)),now);if err!=nil{t.Fatal(err)}
 if err=clean.VerifyConnection(state,now);err!=nil{t.Fatal(err)}
 revoked,err:=ParseRevocationPolicy(makeList(2,true,now.Add(time.Hour)),now);if err!=nil{t.Fatal(err)}
 if err=revoked.VerifyConnection(state,now);err==nil{t.Fatal("revoked leaf accepted")}
 if err=revoked.AdvancesFrom(clean);err!=nil{t.Fatal(err)}
 if err=clean.AdvancesFrom(revoked);err==nil{t.Fatal("CRL rollback accepted")}
 if err=clean.VerifyConnection(state,now.Add(time.Hour));err==nil{t.Fatal("expired CRL accepted")}
 if _,err=ParseRevocationPolicy(makeList(3,false,now),now);err==nil{t.Fatal("expired CRL parsed")}
 if err=clean.VerifyConnection(tls.ConnectionState{},now);err==nil{t.Fatal("unverified chain accepted")}
}
