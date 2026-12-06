//go:build freebsd || linux

// Synthetic native correlation fixture only. Never install in a live service.
package main

import (
 "bytes"
 "errors"
 "flag"
 "fmt"
 "os"
 "path/filepath"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
)

const sensor="correlation-native-fixture"
func main(){if e:=run();e!=nil{fmt.Fprintln(os.Stderr,e);os.Exit(1)}}
func run()error{
 action:=flag.String("action","","seed, b-proof, hold, retire, replay, keys")
 ready:=flag.String("ready","","isolated READY")
 b:=flag.String("b","","fixture B root")
 feed:=flag.String("completion","","writer feed")
 proof:=flag.String("proof","","verifier feed")
 ack:=flag.String("ack","","catalog ack")
 profile:=flag.String("profile","rp1","rp1 or rp2")
 originals:=flag.Int("originals",16,"number of observation originals")
 records:=flag.Int("records",5000,"even observations per original")
 flag.Parse()
 // Keep the original small-fixture limit; the sole expanded workload is
 // explicitly pinned to 3200 x 5000 mixed observations in an isolated root.
 large:=*profile=="rp2"&&*originals==3200&&*records==5000
 if flag.NArg()!=0||os.Geteuid()==0||*originals<2||*records<2||*records>sensoringest.MaxBatchRecords||*records%2!=0||(!large&&(*originals>256||int64(*originals)*int64(*records)>2000000)){return errors.New("invalid fixture bounds")}
 if *profile!="rp1"&&*profile!="rp2"||*profile=="rp2"&&*records%200!=0{return errors.New("invalid fixture profile or mixed-hour alignment")}
 if filepath.Base(*ready)!="archive-test-ready"{return errors.New("fixture-only READY root required")}
 if _,e:=os.Stat(filepath.Join(*ready,".archive-acceptance"));e!=nil{return e}
 batches:=make([]sensoringest.Batch,0,*originals+1)
 for i:=0;i<*originals;i++{batches=append(batches,sensoringest.Batch{SensorID:sensor,Stream:sensoringest.Observations,SchemaVersion:"6",BatchID:fmt.Sprintf("correlation-%04d",i)})}
 batches=append(batches,sensoringest.Batch{SensorID:sensor,Stream:sensoringest.Identity,SchemaVersion:"1",BatchID:"correlation-unsupported"})
 key:=func(batch sensoringest.Batch)(string,error){return sensoringest.ReadyKey(batch.SensorID,batch.Stream,batch.BatchID)}
 if *action=="keys"{for _,batch:=range batches{k,e:=key(batch);if e!=nil{return e};fmt.Println(k)};return nil}
 if *action=="b-proof"{
  for _,batch:=range batches{k,e:=key(batch);if e!=nil{return e};r,e:=sensoringest.ReadReadyReceipt(*ready,k);if e!=nil{return e};if e=sensoringest.PublishVerificationProof(*b,k,r);e!=nil{return e}}
  fmt.Printf("FIXTURE_B_PROOFS_ONLY count=%d\n",len(batches));return nil
 }
 s,e:=sensoringest.OpenReadyCustodyV6(*ready);if e!=nil{return e}
 if e=s.EnableTieredRetirement(sensoringest.TieredRetirementConfig{BRoot:*b,CompletionRoot:*feed,ArchiveProofRoot:*proof,CatalogAckRoot:*ack});e!=nil{return e}
 switch *action{
 case "seed","replay":
  for i,batch:=range batches{
   if batch.Stream==sensoringest.Identity{
    batch.Payload=[]byte(`{"observed_at":"2026-12-06T12:00:00Z","schema_version":"1","record_type":"endpoint_identity_snapshot","endpoints":[]}`+"\n")
   }else{
    var raw bytes.Buffer
    o:=v5.New();o.SensorID=sensor;o.Observed.Interface="fixture0";o.Observed.InterfaceIndex=2;o.Context.VLANID=20
    o.Observed.Network.Protocol="tcp";o.Observed.Network.DestinationIP="192.0.2.10"
    o.Observed.TLS=v5.TLS{ClientHelloObserved:true,SNI:"Fixture.Example."}
    o.Observed.DNS.MessageType="response"
    o.Observed.DNS.QueryName="not-the-owner.example"
    o.Observed.DNS.Answers=[]v5.DNSRecord{
     {Class:"IN",Type:"A",Name:"Fixture.Example.",Value:"192.0.2.20"},
     {Class:"IN",Type:"A",Name:"fixture.example",Value:"192.0.2.20"},
     {Class:"IN",Type:"AAAA",Name:"fixture.example",Value:"2001:db8::20"},
    }
    edge:=time.Date(2026,12,6,12,0,0,0,time.UTC)
    for j:=0;j<*records;j++{
     // Identical deterministic distribution in each original; both hours
     // include exact nanosecond boundaries and duplicate DNS answers.
     o.ObservedAt=edge.Add(time.Duration(j%(*records/2))*time.Nanosecond)
     if j>=*records/2{o.ObservedAt=o.ObservedAt.Add(time.Hour)}
     if *profile=="rp2"{
      k:=j%100
      host:=fmt.Sprintf("s%02d.fixture.example",k)
      if j%10==9{k=i*(*records)+j;host=fmt.Sprintf("u%07d.fixture.example",k)}
      octet:=k%200+1
      o.Observed.Network.DestinationIP=fmt.Sprintf("192.0.2.%d",octet)
      o.Observed.TLS.SNI=host
      o.Observed.DNS.Answers[0].Name=host+".";o.Observed.DNS.Answers[1].Name=host;o.Observed.DNS.Answers[2].Name=host
      o.Observed.DNS.Answers[0].Value=fmt.Sprintf("198.51.100.%d",octet);o.Observed.DNS.Answers[1].Value=o.Observed.DNS.Answers[0].Value
      o.Observed.DNS.Answers[2].Value=fmt.Sprintf("2001:db8::%x",octet)
     }
     row,e:=v6.Encode(o);if e!=nil{return e}
     if raw.Len()+len(row)+1>sensoringest.MaxBatchBytes{return errors.New("fixture exceeds receiver single-batch byte bound")}
     raw.Write(row);raw.WriteByte('\n')
    }
    batch.Payload=raw.Bytes()
   }
   got,e:=s.Preserve(batch);if e!=nil{return e}
   if *action=="seed"&&got.AlreadyPreserved||*action=="replay"&&!got.AlreadyPreserved{return errors.New("unexpected replay result")}
  }
 case "hold","retire":
  n,e:=s.ReapVerified(*b);if e!=nil{return e}
  if *action=="hold"&&n!=0||*action=="retire"&&n!=len(batches){return fmt.Errorf("unexpected retired count %d",n)}
  for _,batch:=range batches{k,e:=key(batch);if e!=nil{return e};ok,e:=sensoringest.RetiredComplete(*ready,k);if e!=nil||ok!=(*action=="retire"){return errors.New("unexpected retirement state")}}
 default:return errors.New("unknown fixture action")
 }
 fmt.Printf("CORRELATION_FIXTURE_PASS action=%s originals=%d records=%d\n",*action,len(batches),(*originals)*(*records)+1)
 return nil
}
