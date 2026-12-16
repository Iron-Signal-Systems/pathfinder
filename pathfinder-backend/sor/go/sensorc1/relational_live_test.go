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
 o:=LiveOptions{Side:string(role),Directory:opts.ReadyRoot,StateDir:state,Relational:true,V7Admission:true,WirelessAdmission:true,Sensor:sensor}
 first:=&relationalLiveWorker{dispatch:d,options:o,conn:conn}
 pool:=newLivePool(ctx,1,1,first,func(context.Context)(liveWorker,error){t.Fatal("unexpected second worker");return nil,context.Canceled},o.Side)
 defer pool.close()
 progress,e:=liveScanKeysMode(o,pool,nil,true,nil);if e!=nil{t.Fatal(e)}
 return progress
}
