package dispatch

import(
 "context"
 "crypto/sha256"
 "errors"
 "io"
 "os"
 "os/exec"
 "path/filepath"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/custody"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/observable"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/processing"
)
type journal struct{w Work;stages int;sealed,accepted bool;state string;claims int;fail bool}
func(j *journal)Claim(context.Context,[]string,time.Duration,time.Duration,int)(Work,bool,error){j.claims++;return j.w,true,nil}
func(j *journal)Sink(Work)processing.Sink{return j}
func(j *journal)Stage(_ context.Context,b processing.Batch)error{j.stages++;return nil}
func(j *journal)Seal(_ context.Context,p processing.Proof)error{j.sealed=true;return nil}
func(j *journal)Accept(_ context.Context,w Work,_ int,_ int64)error{if !j.sealed&&!w.Sealed{return errors.New("not sealed")};j.accepted=true;return nil}
func(j *journal)Finish(_ context.Context,w Work,s string)(string,error){j.state=s;return s,nil}
func TestVerifiedDispatcher(t *testing.T){
 z,e:=exec.LookPath("zstd");if e!=nil{t.Skip("requires native zstd")}
 for _,bad:=range []bool{false,true}{
  t.Run(map[bool]string{false:"valid",true:"corrupt"}[bad],func(t *testing.T){
   ctx:=context.Background();root:=t.TempDir();stage,art:=filepath.Join(root,"stage"),filepath.Join(root,"art")
   for _,p:=range []string{stage,art}{if e:=os.Mkdir(p,0700);e!=nil{t.Fatal(e)}}
   store:=custody.Store{StagingDir:stage,ArtifactDir:art,ZstdPath:z,Level:3}
   raw:="example.org\n";digest:=sha256.Sum256([]byte(raw))
   rec,e:=store.Preserve(ctx,4096,8192,func(w io.Writer)(int64,[32]byte,error){n,e:=io.WriteString(w,raw);return int64(n),digest,e});if e!=nil{t.Fatal(e)}
   if bad{files,e:=os.ReadDir(art);if e!=nil||len(files)!=1{t.Fatal(files,e)};f,e:=os.OpenFile(filepath.Join(art,files[0].Name()),os.O_APPEND|os.O_WRONLY,0600);if e!=nil{t.Fatal(e)};if _,e=f.WriteString("invalid trailing frame");e!=nil{t.Fatal(e)};f.Close();rec.StoredBytes+=int64(len("invalid trailing frame"))}
   j:=&journal{w:Work{Job:processing.Job{JobID:1,RetrievalID:2,CollectionID:3,ArtifactID:4,ArtifactSHA256:digest,OriginalBytes:int64(len(raw)),ParserProfile:"fixture"},StoredBytes:rec.StoredBytes,Token:[16]byte{1}}}
   parse:=func(b []byte)(processing.Parsed,error){v,e:=observable.NormalizeDomain(string(b));if e!=nil{return processing.Parsed{},e};return processing.Parsed{Disposition:processing.ClaimRecord,Claim:&processing.Claim{Key:v.Canonical(),IdentityProfile:"id-v1",MappingProfile:"map-v1",Classification:"TEST",Subject:v,Basis:processing.Unknown}},nil}
   d:=Dispatcher{Config:Config{Limits:processing.Limits{MaxRecordBytes:1024,MaxBatchRecords:1,MaxBatchBytes:4096,MaxRecords:100,MaxArtifactBytes:8192},Timeout:time.Minute,JournalTimeout:time.Second,Retry:time.Minute,MaxAttempts:3,MaxJobRecords:100,MaxJobPayloadBytes:1<<20},Store:store,Journal:j,Parsers:map[string]processing.Parser{"fixture":parse}}
   result,did,e:=d.Step(ctx);if !did{t.Fatal("no work",e)}
   if bad{if e==nil||j.sealed||j.accepted||result.State!="PROCESSING_RETRY"{t.Fatal(result,j,e)}}else if e!=nil||!j.sealed||!j.accepted||j.stages!=1||result.State!="PROCESSING_ACCEPTED"{t.Fatal(result,j,e)}
   d.Parsers=nil;if _,did,e=d.Step(ctx);e!=nil||did||j.claims!=1{t.Fatal("empty parser registry queried journal",e)}
  })
 }
}

func TestSessionFinalValidationPrecedesSeal(t *testing.T){
 z,e:=exec.LookPath("zstd");if e!=nil{t.Skip("requires native zstd")}
 ctx:=context.Background();root:=t.TempDir()
 stage,art:=filepath.Join(root,"stage"),filepath.Join(root,"art")
 for _,p:=range []string{stage,art}{if e=os.Mkdir(p,0700);e!=nil{t.Fatal(e)}}
 store:=custody.Store{StagingDir:stage,ArtifactDir:art,ZstdPath:z,Level:3}
 raw:="metadata\n";digest:=sha256.Sum256([]byte(raw))
 rec,e:=store.Preserve(ctx,4096,8192,func(w io.Writer)(int64,[32]byte,error){n,e:=io.WriteString(w,raw);return int64(n),digest,e});if e!=nil{t.Fatal(e)}
 j:=&journal{w:Work{Job:processing.Job{JobID:1,RetrievalID:2,CollectionID:3,ArtifactID:4,ArtifactSHA256:digest,OriginalBytes:int64(len(raw)),ParserProfile:"session"},StoredBytes:rec.StoredBytes,Token:[16]byte{1}}}
 sessions:=0
 factory:=func()(processing.Parser,func()error,error){
  sessions++;return func([]byte)(processing.Parsed,error){return processing.Parsed{Disposition:processing.Metadata},nil},func()error{return errors.New("footer validation failed")},nil
 }
 d:=Dispatcher{Config:Config{Limits:processing.Limits{MaxRecordBytes:1024,MaxBatchRecords:1,MaxBatchBytes:4096,MaxRecords:100,MaxArtifactBytes:8192},Timeout:time.Minute,JournalTimeout:time.Second,Retry:time.Minute,MaxAttempts:3,MaxJobRecords:100,MaxJobPayloadBytes:1<<20},Store:store,Journal:j,Factories:map[string]SessionFactory{"session":factory}}
 for i:=0;i<2;i++{result,did,e:=d.Step(ctx);if !did||e==nil||j.sealed||j.accepted||result.State!="PROCESSING_RETRY"{t.Fatal(result,j,e)}}
 if sessions!=2||j.stages!=2{t.Fatal("session not recreated",sessions,j.stages)}
}
