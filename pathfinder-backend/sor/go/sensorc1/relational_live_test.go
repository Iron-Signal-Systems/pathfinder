package sensorc1

import(
 "context"
 "os"
 "testing"
 "time"

 "github.com/jackc/pgx/v5"
)

// Real candidate stage connection, existing adaptive worker pool and
// READY scanner. Exercise exactly one pass to control dependency order.
func scanRetainedFixture(t *testing.T,dsn string,opts relationalDispatchOptions,role relationalStageRole,sensor LiveSensor,state string)LiveProgress{
 t.Helper()
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 conn,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)}
 if _,e=conn.Exec(ctx,"SET ROLE "+pgx.Identifier{retainedRuntimeRoles[role]}.Sanitize());e!=nil{conn.Close(context.Background());t.Fatal(e)}
 d:=&relationalDispatch{role:role,opts:opts}
 switch role{
 case relationalRoleA:d.a,e=prepareRelationalAStage(ctx,conn)
 case relationalRoleB:
  if _,e=conn.Exec(ctx,"SET default_transaction_read_only=on");e==nil{d.b,e=prepareRelationalBStage(ctx,conn)}
 case relationalRoleC:d.c,e=prepareRelationalCStage(ctx,conn)
 }
 if e!=nil{conn.Close(context.Background());t.Fatal(e)}
 if e=os.Chmod(state,0700);e!=nil{conn.Close(context.Background());t.Fatal(e)}
 o:=LiveOptions{Side:string(role),Directory:opts.ReadyRoot,StateDir:state,Sensor:sensor}
 first:=&directRelationalFixtureWorker{&relationalLiveWorker{dispatch:d,options:o,conn:conn}}
 pool:=newRetainedLivePool(ctx,1,1,first,func(context.Context)(liveWorker,error){t.Fatal("unexpected second worker");return nil,context.Canceled},o.Side)
 defer pool.close()
 dispatch:=&liveContinuousState{}
 progress,e:=scanRetainedReady(o,pool,nil,true,dispatch);if e!=nil{t.Fatal(e)}
 // Only this disposable SQL fixture waits for the submitted ownership
 // set to settle, so the next test stage can run in a controlled order.
 // Workers publish their progress before releasing their owned key.
 timer:=time.NewTicker(time.Millisecond);defer timer.Stop()
 for{
  dispatch.ownersMu.Lock()
  pending:=len(dispatch.owners)
  dispatch.ownersMu.Unlock()
  if e=context.Cause(pool.ctx);e!=nil{t.Fatal(e)}
  if pending==0{break}
  select{case <-pool.ctx.Done():t.Fatal(context.Cause(pool.ctx));case <-timer.C:}
 }
 tail:=dispatch.take(o.Side)
 progress.Completed+=tail.Completed
 progress.Records+=tail.Records
 progress.Deferred+=tail.Deferred
 progress.RetentionBlocked+=tail.RetentionBlocked
 return progress
}
