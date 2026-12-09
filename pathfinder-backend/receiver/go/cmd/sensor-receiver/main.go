// sensor-receiver is a development-only mTLS custody endpoint. It does not
// provide database indexing, a delivery checkpoint, or full ingestion acceptance.
package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
	"github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensorreceiver"
)

func main() {
	if err := run(); err != nil { log.Fatalf("sensor receiver stopped: %v", err) }
}

func run() error {
	listen := flag.String("listen", "127.0.0.1:9443", "literal IPv4/IPv6 listening address (no wildcard)")
	certFile := flag.String("server-cert", "", "PEM server certificate path")
	keyFile := flag.String("server-key", "", "PEM server private key path")
	caFile := flag.String("client-ca", "", "dedicated sensor-client trust CA PEM")
	crlFile := flag.String("client-crl", "", "required complete client issuer CRL PEM bundle, atomically refreshed by trusted operator/service")
 crlState := flag.String("client-crl-state-dir","","receiver-owned private persistent CRL state directory")
 crlURL := flag.String("client-crl-url","","optional explicit HTTPS distribution URL")
 crlCA := flag.String("client-crl-source-ca","","dedicated HTTPS distribution trust anchors")
 crlInterval := flag.Duration("client-crl-refresh",time.Minute,"remote CRL refresh interval (10s-1h)")
 intermediateFile := flag.String("client-intermediates", "", "optional issuer intermediate CA PEM bundle (not trust anchors)")
 workers := flag.Int("workers",0,"legacy fixed concurrency (1-8; mutually exclusive with adaptive bounds)")
 minWorkers := flag.Int("min-workers",1,"minimum adaptive receiver concurrency (1-8)")
 maxWorkers := flag.Int("max-workers",8,"maximum adaptive receiver concurrency (1-8)")
 allowFile := flag.String("identities", "", "JSON map of allowed URI SAN -> sensor ID")
	custodyDir := flag.String("custody-dir", "", "legacy private batch envelope directory")
	readyDir := flag.String("ready-dir", "", "receiver-owned raw NDJSON and durable READY directory")
	allowV6 := flag.Bool("development-v6", false, "allow V6 in an isolated development READY directory only; not live acceptance")
 allowV7:=flag.Bool("development-v7",false,"explicit isolated V7 streaming bulk admission; requires V6 gate and SoR retirement")
 wireless:=flag.Bool("development-wireless",false,"explicit mixed wireless backend admission; requires matched schema, A/B and maintenance")
 verificationRoot:=flag.String("verified-dir","","read-only B verification proof directory for relational custody retirement")
 correlationRetirement:=flag.Bool("correlation-retirement",false,"explicit isolated retained B+C retirement epoch; fresh READY only")
 correlationRoot:=flag.String("correlation-completion-dir","","read-only C completion directory")
 correlationContract:=flag.String("correlation-contract-sha256","","approved retained representation digest")
 correlationAuth:=flag.String("correlation-authorization","","explicit isolated retained receiver authorization")
 sorRetirement:=flag.Bool("sor-retirement",false,"explicit isolated transition to SoR B-only retirement; reconcile old archive retirement first")
 archiveCompletion:=flag.String("archive-completion-dir","","read-only writer completion root")
 archiveProof:=flag.String("archive-proof-dir","","read-only independent archive verification root")
 catalogAck:=flag.String("archive-catalog-ack-dir","","read-only durable catalog acknowledgment root")
	bulkBytes := flag.Int64("development-bulk-bytes",0,"explicit isolated bulk transfer ceiling, zero disables, maximum 4 GiB")
 bulkTimeout := flag.Duration("development-bulk-timeout",10*time.Minute,"bounded bulk HTTP transfer and custody timeout")
 flag.Parse()
	if flag.NArg() > 0 { return fmt.Errorf("unexpected positional arguments") }
	if *crlState==""||(*crlURL=="")!=(*crlCA=="")||*crlInterval<10*time.Second||*crlInterval>time.Hour{return fmt.Errorf("invalid client CRL state/source configuration")}
 fixed,adaptive:=false,false
 flag.Visit(func(f *flag.Flag){switch f.Name{case "workers":fixed=true;case "min-workers","max-workers":adaptive=true}})
 if fixed{if adaptive||*workers<1||*workers>8{return fmt.Errorf("invalid fixed worker configuration")};*minWorkers=*workers;*maxWorkers=*workers}
 if *crlFile==""||*minWorkers<1||*maxWorkers>8||*minWorkers>*maxWorkers{return fmt.Errorf("client-crl and worker bounds 1-8 required")}
 if *certFile == "" || *keyFile == "" || *caFile == "" || *allowFile == "" || (*custodyDir == "") == (*readyDir == "") {
		return fmt.Errorf("server-cert, server-key, client-ca, identities and exactly one of ready-dir or legacy custody-dir are required")
	}
	if *bulkBytes!=0&&((!*allowV6&&!*correlationRetirement)||*readyDir==""||*bulkTimeout<time.Minute||*bulkTimeout>30*time.Minute){return fmt.Errorf("bulk requires isolated READY and bounded timeout")}
 if err:=validateCorrelationMode(*correlationRetirement,*sorRetirement,*allowV6,*allowV7,*wireless,*bulkBytes,*readyDir,*verificationRoot,*correlationRoot,*correlationContract,*correlationAuth,*archiveCompletion,*archiveProof,*catalogAck);err!=nil{return err}
 if *readyDir!=""&&! *correlationRetirement{
  if err:=sensoringest.RejectCorrelationCustodyEpoch(*readyDir);err!=nil{return err}
 }
 if *allowV7&&((!*allowV6&&!*correlationRetirement)||*bulkBytes==0||(!*sorRetirement&&!*correlationRetirement)){return fmt.Errorf("development-v7 requires bulk and explicit retirement gate")}
 if *wireless&&(!*allowV7||*verificationRoot==""){return fmt.Errorf("wireless requires V7 and independent B proof root")}
 if *allowV6 && *readyDir=="" {return fmt.Errorf("development-v6 requires ready-dir")}
	host, _, err := net.SplitHostPort(*listen)
	if err != nil || net.ParseIP(host) == nil || net.ParseIP(host).IsUnspecified() {
		return fmt.Errorf("listen must be a literal, non-wildcard IP address and port")
	}
	pair, err := tls.LoadX509KeyPair(*certFile, *keyFile)
	if err != nil { return fmt.Errorf("load TLS server certificate: %w", err) }
	caPEM, err := os.ReadFile(*caFile)
	if err != nil { return fmt.Errorf("read dedicated client CA: %w", err) }
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) { return fmt.Errorf("client CA file has no usable certificates") }
	var intermediatePEM []byte
 if *intermediateFile!=""{intermediatePEM,err=os.ReadFile(*intermediateFile);if err!=nil{return err}}
 var source *sensorreceiver.ClientCRLSource
 if *crlURL!=""{
  raw,e:=os.ReadFile(*crlCA);if e!=nil{return e}
  source,e=sensorreceiver.NewClientCRLSource(*crlURL,raw);if e!=nil{return e}
 }
 revocation,err:=sensorreceiver.OpenClientRevocation(*crlFile,*crlState,caPEM,intermediatePEM,source)
 if err!=nil{return err}
 defer revocation.Close()
 identities, err := readIdentities(*allowFile)
	if err != nil { return err }
	var custody sensorreceiver.BatchCustody
	if *wireless { custody,err=sensoringest.OpenReadyCustodyV7Wireless(*readyDir) } else if *allowV7 { custody,err=sensoringest.OpenReadyCustodyV7(*readyDir) } else if *allowV6 { custody,err=sensoringest.OpenReadyCustodyV6(*readyDir) } else if *readyDir!="" { custody,err=sensoringest.OpenReadyCustody(*readyDir) } else { custody,err=sensoringest.OpenCustody(*custodyDir) }
 if err != nil { return fmt.Errorf("open custody: %w",err) }
 var retirement *sensoringest.ReadyCustody
 tiered:=*archiveCompletion!=""||*archiveProof!=""||*catalogAck!=""
 if *sorRetirement&&(tiered||*verificationRoot==""){return fmt.Errorf("SoR retirement requires B proof root and excludes archive proof roots")}
 if tiered&&(*verificationRoot==""||*archiveCompletion==""||*archiveProof==""||*catalogAck==""){return fmt.Errorf("tiered retirement requires all four proof roots")}
 if *verificationRoot!=""{
  if !*allowV6&&!*correlationRetirement{return fmt.Errorf("retirement requires isolated custody")}
  if err=sensoringest.CheckVerificationRoot(*verificationRoot);err!=nil{return err}
  retirement=custody.(*sensoringest.ReadyCustody)
  if tiered{
   err=retirement.EnableTieredRetirement(sensoringest.TieredRetirementConfig{BRoot:*verificationRoot,CompletionRoot:*archiveCompletion,ArchiveProofRoot:*archiveProof,CatalogAckRoot:*catalogAck})
  }else if *correlationRetirement{
   err=retirement.EnableCorrelationRetirementCandidate(sensoringest.CorrelationRetirementConfig{BRoot:*verificationRoot,CRoot:*correlationRoot,ContractSHA256:*correlationContract})
  }else if *sorRetirement{err=retirement.EnableSoRRetirement(*verificationRoot)}else{err=retirement.EnableRetirement()}
  if err!=nil{return err}
 }
	handler, err := sensorreceiver.NewAdaptiveHandler(custody,identities,*minWorkers,*maxWorkers,revocation.Verify)
	if err != nil { return err }
	if *bulkBytes!=0{if err=handler.EnableBulk(*bulkBytes);err!=nil{return err}}
 server := &http.Server{
		Addr: *listen,
		Handler: handler,
		TLSConfig: &tls.Config{
			MinVersion: tls.VersionTLS13,
			ClientAuth: tls.RequireAndVerifyClientCert,
			ClientCAs: pool,
			Certificates: []tls.Certificate{pair},
            VerifyConnection: revocation.Verify,
		},
		ReadHeaderTimeout: 5*time.Second,
		ReadTimeout: 30*time.Second,
		WriteTimeout: 45*time.Second,
		IdleTimeout: 60*time.Second,
		MaxHeaderBytes: 16<<10,
	}
	if *bulkBytes!=0{server.ReadTimeout=*bulkTimeout;server.WriteTimeout=*bulkTimeout}
 ctx, cancel := signal.NotifyContext(context.Background(),syscall.SIGINT,syscall.SIGTERM)
	defer cancel()
 maintained:=make(chan struct{})
 go func(){defer close(maintained);revocation.Maintain(ctx,source,*crlInterval)}()
 admissionDone:=make(chan struct{})
 go func(){defer close(admissionDone);handler.MaintainAdmission(ctx)}()
 retiredDone:=make(chan struct{})
 go func(){
  defer close(retiredDone)
  if retirement==nil{return}
  ticker:=time.NewTicker(5*time.Second);defer ticker.Stop()
  for{
   n,e:=retirement.ReapVerified(*verificationRoot)
   if e!=nil{log.Printf("PATHFINDER_RETIREMENT_FAILED: %v",e)}else if n>0{log.Printf("PATHFINDER_CUSTODY_RETIRED batches=%d",n)}
   select{case <-ctx.Done():return;case <-ticker.C:}
  }
 }()
 defer func(){cancel();<-maintained;<-admissionDone;<-retiredDone}()
 errorsCh := make(chan error,1)
	go func(){errorsCh<-server.ListenAndServeTLS("","")}()
	log.Printf("Pathfinder development sensor custody receiver listening on %s (mTLS)",*listen)
	select {
	case err := <-errorsCh:
		if errors.Is(err,http.ErrServerClosed) { return nil }
		return err
	case <-ctx.Done():
		closeCtx, done := context.WithTimeout(context.Background(),10*time.Second)
		defer done()
		return server.Shutdown(closeCtx)
	}
}

func readIdentities(path string) (sensorreceiver.IdentityPolicy,error) {
	info, err := os.Lstat(path)
	if err != nil { return nil,fmt.Errorf("identity map: %w",err) }
	if !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 {
		return nil,fmt.Errorf("identity map must be regular and not writable by group/other")
	}
	raw, err := os.ReadFile(path)
	if err != nil { return nil,fmt.Errorf("identity map: %w",err) }
	var m sensorreceiver.IdentityPolicy
	if err := json.Unmarshal(raw,&m); err != nil { return nil,fmt.Errorf("invalid identity map JSON") }
	return m,nil
}
