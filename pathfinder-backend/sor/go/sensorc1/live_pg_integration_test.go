//go:build pathfinder_pg18_integration

package sensorc1

import(
 "context"
 "fmt"
 "os"
 "path/filepath"
 "testing"
 "time"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
)

func TestActualPostgres18ContinuousV6(t *testing.T){
 requireIntegration(t)
 if os.Getenv("RUNNER_TEMP")==""{t.Fatal("native socket not configured")}
 socket:=filepath.Join(os.Getenv("RUNNER_TEMP"),"pathfinder-pg18-socket")
 ctx,cancel:=context.WithTimeout(context.Background(),45*time.Second);defer cancel()
 sensor:=LiveSensor{SensorID:"ci-live-v6",SensorUUID:sensorsor.ID("ci-live-v6-sensor",sensorUUID)}
 pgAdminIntegration(t,fmt.Sprintf("INSERT INTO pathfinder.sensor (sensor_id,sensor_key,sensor_type,display_name) VALUES ('%s','%s','unifi','Continuous V6 test');",sensor.SensorUUID,sensor.SensorID))
 root:=t.TempDir()
 directory:=func(name string,mode os.FileMode)string{
  p:=filepath.Join(root,name)
  if err:=os.Mkdir(p,mode);err!=nil{t.Fatal(err)}
  if err:=os.Chmod(p,mode);err!=nil{t.Fatal(err)}
  return p
 }
 ready:=directory("ready",0750);aState:=directory("a",0700);bState:=directory("b",0700)
 store,err:=sensoringest.OpenReadyCustodyV6(ready);if err!=nil{t.Fatal(err)}
 publish:=func(id string,offset int)string{
  o:=v5.New();o.SensorID=sensor.SensorID;o.ObservedAt=time.Date(2026,11,20,10,0,offset,123456789,time.UTC)
  o.Observed.Network.Protocol="tcp";o.Observed.Network.SourceIP="192.0.2.1";o.Observed.Transport.DestinationPort=443
  o.Observed.DNS.Questions=[]v5.DNSQuestion{{Name:"example.org",Type:"A"}}
  raw,e:=v6.Encode(o);if e!=nil{t.Fatal(e)}
  _,e=store.Preserve(sensoringest.Batch{SensorID:sensor.SensorID,Stream:sensoringest.Observations,SchemaVersion:"6",BatchID:id,Payload:append(raw,'\n')});if e!=nil{t.Fatal(e)}
  key,e:=sensoringest.ReadyKey(sensor.SensorID,sensoringest.Observations,id);if e!=nil{t.Fatal(e)}
  return key
 }
 first:=publish("first",1)
 a:=LiveOptions{Directory:ready,StateDir:aState,Socket:socket,Role:"pathfinder_app",Side:"a",Authorization:CloneWriteAuthorization,Sensor:sensor,MinWorkers:1,MaxWorkers:16,PollInterval:time.Second}
 b:=a;b.StateDir=bState;b.Role="pathfinder_c1_verifier";b.Side="b"
 type running struct{stop context.CancelFunc;done chan error;progress chan LiveProgress}
 start:=func(o LiveOptions)*running{
  c,stop:=context.WithCancel(ctx)
  r:=&running{stop:stop,done:make(chan error,1),progress:make(chan LiveProgress,32)}
  o.Report=func(p LiveProgress){select{case r.progress<-p:default:}}
  go func(){r.done<-RunLive(c,o)}()
  t.Cleanup(stop)
  return r
 }
 wait:=func(r *running,accept func(LiveProgress)bool){
  t.Helper()
  for{select{
  case e:=<-r.done:t.Fatalf("service exited before expected progress: %v",e)
  case p:=<-r.progress:if accept(p){return}
  case <-ctx.Done():t.Fatal("continuous acceptance deadline",ctx.Err())
  }}
 }
 stop:=func(r *running){t.Helper();r.stop();select{case e:=<-r.done:if e!=nil{t.Fatal(e)};case <-ctx.Done():t.Fatal("shutdown deadline")}}
 br:=start(b)
 wait(br,func(p LiveProgress)bool{return p.Deferred==1&&p.Completed==0})
 if _,e:=os.Stat(filepath.Join(bState,first+".done"));!os.IsNotExist(e){t.Fatal("B marked uncommitted source",e)}
 ar:=start(a)
 wait(ar,func(p LiveProgress)bool{return p.Completed==1})
 wait(br,func(p LiveProgress)bool{return p.Completed==1})
 second:=publish("second",2)
 wait(ar,func(p LiveProgress)bool{return p.Completed==1})
 wait(br,func(p LiveProgress)bool{return p.Completed==1})
 stop(ar);stop(br)
 for _,key:=range []string{first,second}{
  for _,state:=range []string{aState,bState}{
   if i,e:=os.Stat(filepath.Join(state,key+".done"));e!=nil||i.Size()!=65{t.Fatal("missing checkpoint",state,key,e)}
  }
 }
 // Simulate SQL commit followed by interruption before A's checkpoint,
 // and B proof followed by interruption before B's checkpoint.
 if err=os.Remove(filepath.Join(aState,second+".done"));err!=nil{t.Fatal(err)}
 if err=os.Remove(filepath.Join(bState,second+".done"));err!=nil{t.Fatal(err)}
 ar=start(a);br=start(b)
 wait(ar,func(p LiveProgress)bool{return p.Completed==1})
 wait(br,func(p LiveProgress)bool{return p.Completed==1})
 stop(ar);stop(br)
 // A and B checkpoints must never be interchangeable.
 wrong:=b;wrong.StateDir=aState
 if err=RunLive(ctx,wrong);err==nil{t.Fatal("wrong side checkpoint accepted")}
 // Force a new independent proof after tamper. B must fail and must
 // not publish a new success checkpoint for the corrupted original.
 batch:=sensorsor.ID("receiver-live-batch-v1",sensor.SensorUUID,"observations","second")
 pgAdminIntegration(t,fmt.Sprintf("UPDATE pathfinder.sensor_dns_question SET question_name='tampered.invalid' WHERE observation_id IN (SELECT observation_id FROM pathfinder.sensor_observation WHERE batch_id='%s');",batch))
 if err=os.Remove(filepath.Join(bState,second+".done"));err!=nil{t.Fatal(err)}
 if err=RunLive(ctx,b);err==nil{t.Fatal("tampered committed evidence accepted")}
 if _,e:=os.Stat(filepath.Join(bState,second+".done"));!os.IsNotExist(e){t.Fatal("B marked corrupted evidence",e)}
}
