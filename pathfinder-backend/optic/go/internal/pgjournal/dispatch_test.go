package pgjournal

import(
 "context"
 "os"
 "testing"
 "time"
)
func TestDispatchSocketIntegration(t *testing.T){
 dir:=os.Getenv("OPTIC_TEST_SOCKET_DIR");if dir==""{t.Skip("requires disposable dispatch fixture")}
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 db,e:=connectRevision(ctx,dir,5432,2,10*time.Second,27);if e!=nil{t.Fatal(e)};defer db.Close()
 j:=DispatchJournal{DB:db}
 if _,ok,e:=j.Claim(ctx,[]string{"missing-profile"},120*time.Second,time.Minute,3);e!=nil||ok{t.Fatal(ok,e)}
 w,ok,e:=j.Claim(ctx,[]string{"fixture-v1"},120*time.Second,time.Minute,3);if e!=nil||!ok||w.Job.JobID!=9001||!w.Sealed{t.Fatal(w,ok,e)}
 if _,ok,e=j.Claim(ctx,[]string{"fixture-v1"},120*time.Second,time.Minute,3);e!=nil||ok{t.Fatal("duplicate admission",ok,e)}
 stale:=w;stale.Token[0]^=1
 if e=j.Accept(ctx,stale,100,1<<20);e==nil{t.Fatal("wrong token accepted")}
 if e=(StageSink{DB:db,Job:w.Job}).Accept(ctx,100,1<<20);e==nil{t.Fatal("direct acceptance bypass")}
 if e=j.Accept(ctx,w,100,1<<20);e!=nil{t.Fatal(e)}
 if state,err:=j.Finish(ctx,w,"PROCESSING_ACCEPTED");err!=nil||state!="PROCESSING_ACCEPTED"{t.Fatal(state,err)}
 if state,err:=j.Finish(ctx,w,"PROCESSING_RETRY");err!=nil||state!="PROCESSING_ACCEPTED"{t.Fatal("terminal replay failed",state,err)}
 if _,ok,e=j.Claim(ctx,[]string{"fixture-v1"},120*time.Second,time.Minute,3);e!=nil||ok{t.Fatal("accepted job requeued",ok,e)}
}
