package sensorc1

import (
 "context"
 "os"
 "path/filepath"
 "testing"
 "time"
)

// This test is invoked inside the disposable PostgreSQL container as
// a real OS user. It never uses SET ROLE, password or TCP fallback.
func TestRetainedPeerRuntime(t *testing.T){
 side:=os.Getenv("PF_RETAINED_PEER_SIDE");if side==""{t.Skip("isolated peer fixture required")}
 root:=os.Getenv("PF_RETAINED_PEER_ROOT");socket:=os.Getenv("PF_RETAINED_PEER_SOCKET")
 contract:=os.Getenv("PF_RETAINED_PEER_CONTRACT")
 if root==""||socket==""||contract==""{t.Fatal("incomplete peer fixture")}
 ctx,cancel:=context.WithTimeout(context.Background(),20*time.Second);defer cancel()
 l:=LiveOptions{Side:side,Role:"pf_retained_"+side,Authorization:CloneWriteAuthorization,Socket:socket,Directory:filepath.Join(root,"ready"),StateDir:filepath.Join(root,"state-"+side),MinWorkers:1,MaxWorkers:1,PollInterval:time.Second,Relational:true,V7Admission:true,WirelessAdmission:true,Sensor:LiveSensor{SensorID:"peer-runtime-fixture",SensorUUID:"00000000-0000-0000-0000-000000000298"}}
 if os.Getenv("PF_RETAINED_PEER_DENY")=="1"{
  conn,e:=retainedRuntimeConnection(ctx,l)
  if e==nil{conn.Close(context.Background());t.Fatal("cross-role peer authentication accepted")}
  return
 }
 // First exercise all role/session checks over a real peer connection.
 conn,e:=retainedRuntimeConnection(ctx,l);if e!=nil{t.Fatal(e)}
 var user string;var local bool
 if e=conn.QueryRow(ctx,"SELECT session_user,inet_server_addr() IS NULL").Scan(&user,&local);e!=nil||user!=l.Role||!local{t.Fatal(user,local,e)}
 if e=conn.Close(ctx);e!=nil{t.Fatal(e)}
 // The actual empty READY service loop must report a completed pass
 // and shut down cleanly. The populated fixture separately exercises
 // the same dispatch and proof code against all seven families.
 reported:=false
 l.Report=func(p LiveProgress){if p.Side==side{reported=true;cancel()}}
 o:=RetainedStageOptions{Live:l,BRoot:filepath.Join(root,"b"),CRoot:filepath.Join(root,"c"),Contract:contract,MaxRecords:64,MaxBytes:1<<20,WirelessRecords:64,ReclaimLimit:16,ReclaimTimeout:5*time.Second,SlotMode:os.Getenv("PF_RETAINED_PEER_SLOT_MODE")=="1",ReportReclaim:func(a,b,c,d,e int64){reported=true;cancel()}}
 if e=RunRetainedStage(ctx,o);e!=nil{t.Fatal(e)}
 if !reported{t.Fatal("peer service did not complete a pass")}
}
