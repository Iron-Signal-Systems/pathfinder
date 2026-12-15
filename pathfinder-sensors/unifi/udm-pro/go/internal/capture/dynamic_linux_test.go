//go:build linux

package capture

import (
 "context"
 "testing"
 "time"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/interfaces"
)
func TestDynamicInterfaceModeValidation(t *testing.T){
 config:=&interfaces.SupervisorConfig{PollInterval:time.Second,StopTimeout:5*time.Second,MaxWorkers:4}
 valid:=Options{Dynamic:config,WorkerEvent:func(interfaces.WorkerEvent){}}
 if err:=validateInterfaceMode(valid);err!=nil{t.Fatal(err)}
 fixed:=valid;fixed.Interfaces=[]string{"eth0"}
 if err:=validateInterfaceMode(fixed);err==nil{t.Fatal("mixed interface policy accepted")}
 fixed=valid;fixed.SelfExclusions=[]SelfExclusion{{Interface:"eth0"}}
 if err:=validateInterfaceMode(fixed);err==nil{t.Fatal("static exclusions accepted")}
 fixed=valid;fixed.WorkerEvent=nil
 if err:=validateInterfaceMode(fixed);err==nil{t.Fatal("unreported dynamic lifecycle accepted")}
}
func TestDynamicCaptureCancelledBeforeStart(t *testing.T){
 ctx,cancel:=context.WithCancel(context.Background());cancel()
 err:=Observe(ctx,Options{ObservationSchema:"7",Dynamic:&interfaces.SupervisorConfig{PollInterval:time.Second,StopTimeout:time.Second,MaxWorkers:2},WorkerEvent:func(interfaces.WorkerEvent){t.Error("unexpected worker event")}})
 if err!=nil{t.Fatal(err)}
}
