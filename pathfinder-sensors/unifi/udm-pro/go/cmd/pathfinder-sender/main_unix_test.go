//go:build linux || freebsd || darwin

package main
import(
 "crypto/x509"
 "net/url"
 "os"
 "path/filepath"
 "testing"
 "time"
)
func TestExplicitClientIdentity(t *testing.T){
 u,_:=url.Parse("spiffe://iss.local/sensors/Gateway")
 now:=time.Now()
 cert:=&x509.Certificate{URIs:[]*url.URL{u},NotBefore:now.Add(-time.Hour),NotAfter:now.Add(time.Hour),ExtKeyUsage:[]x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}
 if err:=validateLeaf(cert,u.String(),now);err!=nil{t.Fatal(err)}
 if err:=validateLeaf(cert,"spiffe://iss.local/sensors/other",now);err==nil{t.Fatal("wrong URI accepted")}
 cert.ExtKeyUsage=nil
 if err:=validateLeaf(cert,u.String(),now);err==nil{t.Fatal("missing client EKU accepted")}
 cert.ExtKeyUsage=[]x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}
 if err:=validateLeaf(cert,u.String(),now.Add(2*time.Hour));err==nil{t.Fatal("expired certificate accepted")}
}
func TestPrivateKeyPermissionGate(t *testing.T){
 root,err:=filepath.EvalSymlinks(t.TempDir());if err!=nil{t.Fatal(err)}
 path:=filepath.Join(root,"key")
 if err=os.WriteFile(path,[]byte("test"),0600);err!=nil{t.Fatal(err)}
 if _,err=readCredential(path,true);err!=nil{t.Fatal(err)}
 if err=os.Chmod(path,0644);err!=nil{t.Fatal(err)}
 if _,err=readCredential(path,true);err==nil{t.Fatal("world-readable key accepted")}
}
func TestSenderConfigGates(t *testing.T){
 c:=Config{SensorID:"Gateway",Root:"/var/lib/pathfinder-managed",MinFreeBytes:1<<30,SettlementReserveBytes:1<<20,ReleaseBytes:map[string]int64{"observations":1<<20,"conntrack":1<<20,"identity":1<<20,"health":1<<20},PoolBytes:32<<20,Workers:4,RolloverSeconds:300,PollSeconds:1,RetrySeconds:5,TimeoutSeconds:60,HealthSeconds:60,MaxReleases:32,MaxReceipts:128,Endpoint:"https://receiver.iss.local:8443/v1/sensor/batches",ServerName:"receiver.iss.local",ClientURI:"spiffe://iss.local/sensors/Gateway",Certificate:"/etc/pathfinder/client.pem",PrivateKey:"/etc/pathfinder/client.key",TrustCA:"/etc/pathfinder/ca.pem",ReceiverCRL:"/etc/pathfinder/receiver.crl.pem",CRLCheckpoint:"/var/lib/pathfinder-pki/crl.checkpoint.pem"}
 if err:=c.validate();err!=nil{t.Fatal(err)}
 delete(c.ReleaseBytes,"identity");delete(c.ReleaseBytes,"conntrack")
 if err:=c.validate();err!=nil{t.Fatal(err)}
 c.ReleaseBytes["unexpected"]=1<<20
 if err:=c.validate();err==nil{t.Fatal("unknown lane accepted")}
 delete(c.ReleaseBytes,"unexpected")
 delete(c.ReleaseBytes,"health")
 if err:=c.validate();err==nil{t.Fatal("missing health accepted")}
 c.ReleaseBytes["health"]=1<<20
 c.ObservationSchema="7";if err:=c.validate();err==nil{t.Fatal("V7 without bulk accepted")}
 c.BulkBytes=8<<20;c.Workers=1;if err:=c.validate();err!=nil{t.Fatal(err)}
 c.ObservationSchema="8";if err:=c.validate();err==nil{t.Fatal("unknown observation version accepted")}
 c.ObservationSchema="";c.BulkBytes=0
 c.Workers=17;if err:=c.validate();err==nil{t.Fatal("worker bound ignored")}
 c.Workers=4;c.Endpoint="http://receiver.iss.local/v1/sensor/batches";if err:=c.validate();err==nil{t.Fatal("HTTP allowed")}
}
