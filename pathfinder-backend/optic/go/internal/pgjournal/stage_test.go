package pgjournal

import(
 "context"
 "crypto/sha256"
 "os"
 "strings"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/observable"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/processing"
)
func TestStageSocketIntegration(t *testing.T){
 dir:=os.Getenv("OPTIC_TEST_SOCKET_DIR");if dir==""{t.Skip("requires disposable PostgreSQL staging fixture")}
 ctx,cancel:=context.WithTimeout(context.Background(),20*time.Second);defer cancel()
 db,e:=connectRevision(ctx,dir,5432,2,5*time.Second,27);if e!=nil{t.Fatal(e)};defer db.Close()
 raw:="#driver\nexample.org\n"
 j:=processing.Job{JobID:9001,RetrievalID:9001,CollectionID:9001,ArtifactID:9001,ArtifactSHA256:sha256.Sum256([]byte(raw)),OriginalBytes:int64(len(raw)),ParserProfile:"fixture-v1"}
 sink:=StageSink{DB:db,Job:j}
 limits:=processing.Limits{MaxRecordBytes:1024,MaxBatchRecords:1,MaxBatchBytes:4096,MaxRecords:100,MaxArtifactBytes:8192}
 parse:=func(line []byte)(processing.Parsed,error){
  if strings.HasPrefix(string(line),"#"){return processing.Parsed{Disposition:processing.Metadata},nil}
  v,e:=observable.NormalizeDomain(string(line));if e!=nil{return processing.Parsed{},e}
  c:=processing.Claim{Key:v.Canonical(),IdentityProfile:"fixture-id-v1",MappingProfile:"fixture-map-v1",Classification:"TEST_ASSERTION",Subject:v,Basis:processing.Unknown}
  return processing.Parsed{Disposition:processing.ClaimRecord,Claim:&c},nil
 }
 var proof processing.Proof
 for i:=0;i<2;i++{proof,e=processing.ProcessLines(ctx,j,limits,strings.NewReader(raw),parse,sink);if e!=nil||proof.Batches!=2||proof.Claims!=1{t.Fatal(proof,e)}}
 proof.Claims=2;proof.MetadataRecords=0
 if e=sink.Seal(ctx,proof);e==nil{t.Fatal("conflicting seal accepted")}
 var n int
 if e=db.QueryRowContext(ctx,"SELECT count(*) FROM optic_runtime.processing_stage_batch").Scan(&n);e==nil{t.Fatal("runtime has direct staging table access")}
}
