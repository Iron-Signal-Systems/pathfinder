package acquisition

import (
 "context"
 "errors"
 "os"
 "path/filepath"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/source"
)

type recoveryJournal struct{*journal;due time.Time;active [16]byte;bad string}
func(j recoveryJournal)Schedule(_ context.Context,c source.Collection)(ScheduleState,error){
 if c.Key==j.bad{return ScheduleState{},errors.New("schedule unavailable")}
 if c.Key=="active"{return ScheduleState{j.due,j.active},nil}
 return ScheduleState{NextDue:j.due},nil
}
func TestStartupRecovery(t *testing.T){
 r,c,a,j:=fixture(t);ctx:=context.Background()
 attempt:=Attempt{[16]byte{7},c,time.Now().UTC()}
 if err:=j.Begin(ctx,attempt);err!=nil{t.Fatal(err)}
 receipt:=TerminalReceipt{attempt,Outcome{CompletedAt:attempt.StartedAt.Add(time.Second),FailureClass:"ACQUISITION_OR_CUSTODY_FAILED"}}
 if err:=r.Receipts.Save(receipt);err!=nil{t.Fatal(err)}
 active:=c;active.Key="active";bad:=c;bad.Key="bad"
 due:=time.Now().Add(time.Hour)
 db:=recoveryJournal{j,due,[16]byte{8},"bad"}
 report,err:=Recover(ctx,r.Receipts,r.Store,db,[]source.Collection{c,active,bad},[]source.Adapter{a},32)
 if err!=nil||report.Replayed!=1||len(report.Ready)!=1||len(report.Blocked)!=2||!report.Ready[0].Due.Equal(due){t.Fatal(report,err)}
 if _,err=r.Receipts.Load(attempt.ID);!os.IsNotExist(err){t.Fatal("settled receipt retained",err)}
 if !j.finished||report.Blocked[0].Reason!="ACTIVE_ATTEMPT_NEEDS_RECONCILIATION"||report.Blocked[1].Reason!="SCHEDULE_UNAVAILABLE"{t.Fatal(report)}
}
func TestStartupUnresolvedReceipt(t *testing.T){
 r,c,a,j:=fixture(t);ctx:=context.Background();attempt:=Attempt{[16]byte{9},c,time.Now().UTC()}
 if err:=j.Begin(ctx,attempt);err!=nil{t.Fatal(err)}
 if err:=r.Receipts.Save(TerminalReceipt{attempt,Outcome{CompletedAt:attempt.StartedAt.Add(time.Second),FailureClass:"ACQUISITION_OR_CUSTODY_FAILED"}});err!=nil{t.Fatal(err)}
 j.failFinish=true
 other:=c;other.Key="other"
 report,err:=Recover(ctx,r.Receipts,r.Store,recoveryJournal{j,time.Now(),[16]byte{},""},[]source.Collection{c,other},[]source.Adapter{a},32)
 if err!=nil||len(report.Ready)!=1||report.Ready[0].Key!="fixture/other"||len(report.Blocked)!=1||report.Replayed!=0{t.Fatal(report,err)}
 if _,err=r.Receipts.Load(attempt.ID);err!=nil{t.Fatal("lost unresolved receipt",err)}
}
func TestStartupBoundAndUnknown(t *testing.T){
 r,c,a,j:=fixture(t);db:=recoveryJournal{j,time.Now(),[16]byte{},""}
 for _,name:=range []string{".receipt-one",".receipt-two"}{if err:=os.WriteFile(filepath.Join(r.Receipts.Dir,name),[]byte("partial"),0600);err!=nil{t.Fatal(err)}}
 if _,err:=Recover(context.Background(),r.Receipts,r.Store,db,[]source.Collection{c},[]source.Adapter{a},1);err==nil{t.Fatal("exceeded bounded scan")}
 if err:=os.WriteFile(filepath.Join(r.Receipts.Dir,"unknown"),nil,0600);err!=nil{t.Fatal(err)}
 if _,err:=Recover(context.Background(),r.Receipts,r.Store,db,[]source.Collection{c},[]source.Adapter{a},32);err==nil{t.Fatal("accepted unidentified receipt")}
}
