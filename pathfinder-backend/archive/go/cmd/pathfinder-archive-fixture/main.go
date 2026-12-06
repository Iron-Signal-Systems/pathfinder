//go:build freebsd || linux

// Isolated acceptance fixture. Never package with the operational service.
// A fixture B proof is not independent relational B acceptance.
package main

import (
 "errors"
 "flag"
 "fmt"
 "os"
 "path/filepath"
 "time"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
)

const sensor="archive-c220-fixture"
func main(){if e:=run();e!=nil{fmt.Fprintln(os.Stderr,e);os.Exit(1)}}
func batches()([]sensoringest.Batch,error){
 edge:=time.Date(2026,12,30,1,0,0,0,time.UTC)
 var raw []byte
 for _,at:=range []time.Time{edge.Add(-time.Nanosecond),edge,edge.Add(time.Second)}{
  o:=observation.New();o.SensorID=sensor;o.ObservedAt=at;o.Observed.Network.Protocol="tcp"
  b,e:=v6.Encode(o);if e!=nil{return nil,e};raw=append(raw,b...);raw=append(raw,'\n')
 }
 stamp:="\"observed_at\":\"2026-12-30T00:45:25Z\""
 return []sensoringest.Batch{
  {SensorID:sensor,Stream:sensoringest.Observations,SchemaVersion:"6",BatchID:"fixture-original",Payload:raw},
  {SensorID:sensor,Stream:sensoringest.Conntrack,SchemaVersion:"1",BatchID:"fixture-original",Payload:[]byte("{"+stamp+`,"schema_version":"1","record_type":"conntrack_event","event_type":"new","original":{},"reply":{},"original_counters":{},"reply_counters":{}}`+"\n")},
  {SensorID:sensor,Stream:sensoringest.Identity,SchemaVersion:"1",BatchID:"fixture-original",Payload:[]byte("{"+stamp+`,"schema_version":"1","record_type":"endpoint_identity_snapshot","endpoints":[]}`+"\n")},
  {SensorID:sensor,Stream:sensoringest.Health,SchemaVersion:"2",BatchID:"fixture-original",Payload:[]byte("{"+stamp+`,"schema_version":"2","record_type":"sensor_health","capture":{},"conntrack":{},"identity":{},"storage":{}}`+"\n")},
 },nil
}
func run()error{
 action:=flag.String("action","","seed, b-proof, hold, retire, replay, keys")
 ready:=flag.String("ready","","isolated READY")
 b:=flag.String("b","","fixture B proof root")
 feed:=flag.String("completion","","writer feed")
 proof:=flag.String("proof","","verifier proof")
 ack:=flag.String("ack","","catalog ack")
 flag.Parse()
 if flag.NArg()!=0||os.Geteuid()==0{return errors.New("fixture must run non-root")}
 bs,e:=batches();if e!=nil{return e}
 if *action=="keys"{
  for _,batch:=range bs{k,e:=sensoringest.ReadyKey(batch.SensorID,batch.Stream,batch.BatchID);if e!=nil{return e};fmt.Println(k)}
  return nil
 }
 // Root name, marker and synthetic identity fence this executable from
 // live custody. The acceptance driver creates this fresh namespace.
 if filepath.Base(*ready)!="archive-test-ready"{return errors.New("fixture-only READY root required")}
 if _,e=os.Stat(filepath.Join(*ready,".archive-acceptance"));e!=nil{return e}
 if *action=="b-proof"{
  for _,batch:=range bs{
   k,e:=sensoringest.ReadyKey(batch.SensorID,batch.Stream,batch.BatchID);if e!=nil{return e}
   r,e:=sensoringest.ReadReadyReceipt(*ready,k);if e!=nil{return e}
   if e=sensoringest.PublishVerificationProof(*b,k,r);e!=nil{return e}
  }
  fmt.Println("FIXTURE_B_PROOFS_ONLY count=4");return nil
 }
 s,e:=sensoringest.OpenReadyCustodyV6(*ready);if e!=nil{return e}
 if e=s.EnableTieredRetirement(sensoringest.TieredRetirementConfig{BRoot:*b,CompletionRoot:*feed,ArchiveProofRoot:*proof,CatalogAckRoot:*ack});e!=nil{return e}
 switch *action{
 case "seed","replay":
  for _,batch:=range bs{
   got,e:=s.Preserve(batch);if e!=nil{return e}
   if *action=="seed"&&got.AlreadyPreserved||*action=="replay"&&!got.AlreadyPreserved{return errors.New("unexpected replay result")}
  }
 case "hold","retire":
  n,e:=s.ReapVerified(*b);if e!=nil{return e}
  if *action=="hold"&&n!=0||*action=="retire"&&n!=len(bs){return fmt.Errorf("unexpected retired count %d",n)}
  for _,batch:=range bs{
   k,e:=sensoringest.ReadyKey(batch.SensorID,batch.Stream,batch.BatchID);if e!=nil{return e}
   ok,e:=sensoringest.RetiredComplete(*ready,k);if e!=nil{return e}
   if ok!=(*action=="retire"){return errors.New("unexpected retirement state")}
   if *action=="hold"{if _,e=sensoringest.ReadReadyReceipt(*ready,k);e!=nil{return e}}
  }
 default:return errors.New("unknown fixture action")
 }
 fmt.Printf("ARCHIVE_FIXTURE_PASS action=%s originals=%d\n",*action,len(bs))
 return nil
}

