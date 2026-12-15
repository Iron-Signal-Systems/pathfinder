package acquisition

import (
 "context"
 "crypto/sha256"
 "errors"
 "io"
 "os"
 "os/exec"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/budget"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/custody"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/source"
)
type journal struct{ began,finished bool; failBegin,failFinish bool; outcome Outcome; id [16]byte }
func(j *journal)Begin(_ context.Context,a Attempt)error{j.began=true;j.id=a.ID;if j.failBegin{return errors.New("begin")};return nil}
func(j *journal)Finish(_ context.Context,a Attempt,o Outcome)error{if !j.began||j.id!=a.ID{return errors.New("identity")};j.finished=true;j.outcome=o;if j.failFinish{return errors.New("finish")};return nil}
func fixture(t *testing.T)(Runner,source.Collection,source.Adapter,*journal){
 t.Helper();z,e:=exec.LookPath("zstd");if e!=nil{t.Skip("zstd unavailable")};a,b:=t.TempDir(),t.TempDir();for _,d:=range []string{a,b}{if e=os.Chmod(d,0700);e!=nil{t.Fatal(e)}}
 cap,e:=budget.New(budget.Limits{ParentBytes:100000,StagingBytes:20000,ArtifactBytes:20000,PoolReserveBytes:1000,CriticalPercent:90,MaxSampleAge:time.Minute});if e!=nil{t.Fatal(e)};if e=cap.Refresh(budget.Sample{At:time.Now(),PoolFree:100000});e!=nil{t.Fatal(e)}
 receipts:=t.TempDir();if e=os.Chmod(receipts,0700);e!=nil{t.Fatal(e)};j:=&journal{};r:=Runner{Receipts:ReceiptStore{receipts},Budget:cap,Store:custody.Store{StagingDir:a,ArtifactDir:b,ZstdPath:z,Level:3},Journal:j,Approve:func(context.Context,source.Collection)error{return nil},OperationTimeout:time.Second*10,JournalTimeout:time.Second,StoredLimit:2048,OverheadBytes:1024}
 adapter:=source.Adapter{Key:"fixture",Endpoint:"https://feed.example.test/list",Snapshot:true}
 c:=source.Collection{Provider:"fixture",Key:"networks",Adapter:adapter.Key,Endpoint:adapter.Endpoint,Enabled:true,PolicyRef:"approved-v1",CommercialUse:source.Allowed,Redistribution:source.Unknown,ScheduleSeconds:3600,TimeoutSeconds:30,RetrySeconds:60,MaxBytes:1024,MaxExpandedBytes:2048}
 return r,c,adapter,j
}
func TestBoundaries(t *testing.T){for _,tc:=range []struct{name string;begin,finish,fetch,paused bool;state string;calls int}{{"success",false,false,false,false,Registered,1},{"begin uncertain",true,false,false,false,Unresolved,0},{"finish uncertain",false,true,false,false,Unresolved,1},{"download failure",false,false,true,false,Failed,1},{"capacity denied",false,false,false,true,NotAdmitted,0}}{t.Run(tc.name,func(t *testing.T){r,c,a,j:=fixture(t);j.failBegin=tc.begin;j.failFinish=tc.finish;r.Budget.Pause(tc.paused);calls:=0;f:=func(_ context.Context,_ source.Collection,_ source.Adapter,_ source.Approval,w io.Writer)(source.Receipt,error){calls++;if !j.began{t.Fatal("download before durable begin")};if tc.fetch{return source.Receipt{},errors.New("download")};n,e:=io.WriteString(w,"fixture");return source.Receipt{Bytes:int64(n),SHA256:sha256.Sum256([]byte("fixture"))},e};v,e:=r.run(context.Background(),c,a,f);if v.State!=tc.state||(e==nil)!=(tc.state==Registered)||calls!=tc.calls{t.Fatal(v,e,calls)};if tc.paused&&j.began{t.Fatal("started denied work")};if tc.begin&&j.finished{t.Fatal("finished unknown begin")};if tc.state==Registered&&(!j.finished||j.outcome.Artifact==nil||v.Artifact==nil){t.Fatal("missing durable custody receipt")};if tc.fetch&&(!j.finished||j.outcome.FailureClass==""||j.outcome.Artifact!=nil){t.Fatal("missing terminal failure")};if tc.finish&&v.Artifact==nil{t.Fatal("lost unresolved receipt")};if tc.finish{if _,err:=r.Receipts.Load(v.AttemptID);err!=nil{t.Fatal("lost receipt",err)}};if tc.state==Registered||tc.state==Failed{if _,err:=r.Receipts.Load(v.AttemptID);!os.IsNotExist(err)||v.ReceiptCleanupPending{t.Fatal("receipt cleanup not proven",err)}}})}}
