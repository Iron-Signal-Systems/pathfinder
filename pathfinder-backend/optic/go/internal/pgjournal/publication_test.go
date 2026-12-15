package pgjournal

import (
 "context"
 "crypto/sha256"
 "encoding/json"
 "os"
 "strings"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/observable"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/processing"
)
type corruptSink struct{StageSink}
func(s corruptSink)Stage(ctx context.Context,b processing.Batch)error{
 if b.Ordinal==1{
  b.Records[0].Assertion.SHA256=[32]byte{}
  data,e:=json.Marshal(struct{Job processing.Job;Ordinal int64;Records []processing.Record}{b.Job,b.Ordinal,b.Records});if e!=nil{return e}
  b.SHA256=sha256.Sum256(data);b.PayloadBytes=len(data)
 }
 return s.StageSink.Stage(ctx,b)
}
func TestPublicationSocketIntegration(t *testing.T){
 dir:=os.Getenv("OPTIC_TEST_SOCKET_DIR");if dir==""{t.Skip("requires disposable PostgreSQL publication fixtures")}
 ctx,cancel:=context.WithTimeout(context.Background(),45*time.Second);defer cancel()
 db,e:=connectRevision(ctx,dir,5432,2,20*time.Second,27);if e!=nil{t.Fatal(e)};defer db.Close()
 raw:="ip\nnetwork\nendpoint\ndomain\nurl\nhash\ncertificate\ncve\nasn\nemail\ndomain\ndomain-revised\n"
 parse:=func(line []byte)(processing.Parsed,error){
  name:=string(line);key:=name;classification:="TEST_ASSERTION"
  var v observable.Value;var e error
  switch name{
  case "ip":v,e=observable.NormalizeIP("192.0.2.1")
  case "network":v,e=observable.NormalizeNetwork("192.0.2.0/24")
  case "endpoint":v,e=observable.NormalizeEndpoint("192.0.2.1",443,6)
  case "domain","domain-revised":v,e=observable.NormalizeDomain("example.org");key="domain";if name=="domain-revised"{classification="CHANGED"}
  case "url":v,e=observable.NormalizeURL("https://example.org/A?x=1")
  case "hash":v,e=observable.NormalizeFileHash("SHA256",strings.Repeat("ab",32))
  case "certificate":v,e=observable.NormalizeCertificate(strings.Repeat("ab",32))
  case "cve":v,e=observable.NormalizeCVE("CVE-2026-12345")
  case "asn":v,e=observable.NormalizeASN("AS42")
  case "email":v,e=observable.NormalizeEmail("Case@example.org")
  case "bad":v,e=observable.NormalizeDomain("other.org")
  default:t.Fatal("unexpected fixture")
  }
  if e!=nil{return processing.Parsed{},e}
  c:=processing.Claim{Key:key,IdentityProfile:"fixture-id-v1",MappingProfile:"fixture-map-v1",Classification:classification,Subject:v,Basis:processing.Unknown}
  return processing.Parsed{Disposition:processing.ClaimRecord,Claim:&c},nil
 }
 lim:=processing.Limits{MaxRecordBytes:128,MaxBatchRecords:5,MaxBatchBytes:8192,MaxRecords:100,MaxArtifactBytes:8192}
 for _,id:=range []int64{9002,9003}{
  j:=processing.Job{JobID:id,RetrievalID:id,CollectionID:9002,ArtifactID:9002,ArtifactSHA256:sha256.Sum256([]byte(raw)),OriginalBytes:int64(len(raw)),ParserProfile:"fixture-v1"}
  s:=StageSink{DB:db,Job:j}
  if e=s.Accept(ctx,100,1<<20);e==nil{t.Fatal("unsealed job accepted")}
  proof,e:=processing.ProcessLines(ctx,j,lim,strings.NewReader(raw),parse,s);if e!=nil||proof.Claims!=12{t.Fatal(proof,e)}
  if e=s.Accept(ctx,1,1<<20);e==nil{t.Fatal("record budget ignored")}
  if e=s.Accept(ctx,100,1);e==nil{t.Fatal("byte budget ignored")}
  for i:=0;i<2;i++{if e=s.Accept(ctx,100,1<<20);e!=nil{t.Fatal(e)}}
 }
 raw="ip\nbad\n"
 j:=processing.Job{JobID:9004,RetrievalID:9004,CollectionID:9002,ArtifactID:9004,ArtifactSHA256:sha256.Sum256([]byte(raw)),OriginalBytes:int64(len(raw)),ParserProfile:"fixture-v1"}
 s:=StageSink{DB:db,Job:j};lim.MaxBatchRecords=1
 if _,e=processing.ProcessLines(ctx,j,lim,strings.NewReader(raw),parse,corruptSink{s});e!=nil{t.Fatal(e)}
 if e=s.Accept(ctx,100,1<<20);e==nil{t.Fatal("invalid semantic digest accepted")}
 if e=s.Accept(ctx,100,1<<20);e==nil{t.Fatal("invalid replay accepted")}
}
