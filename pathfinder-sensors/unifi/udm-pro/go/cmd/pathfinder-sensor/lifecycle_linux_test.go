//go:build linux

package main

import(
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/healthhistory"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/sender"
)
func TestManagedLifecycleFailureIsStickyAndIndependent(t *testing.T){
 l:=newManagedLifecycle(time.Now().UTC())
 l.set("observations",healthhistory.ProducerRunning)
 l.set("conntrack",healthhistory.ProducerRunning)
 l.set("observations",healthhistory.ProducerFailed)
 l.set("observations",healthhistory.ProducerStopped)
 l.set("observations",healthhistory.ProducerRunning)
 states:=l.snapshot(func(name string)sender.PressureStats{
  if name=="observations"{return sender.PressureStats{Retries:7,Expired:2}}
  return sender.PressureStats{}
 })
 if len(states)!=4||states[0].State!=healthhistory.ProducerFailed||states[0].PressureExpired!=2||states[1].State!=healthhistory.ProducerRunning||states[2].State!=healthhistory.ProducerStarting{t.Fatal(states)}
}
func TestManagedPipelineRequiresAdmissionRetry(t *testing.T){
 l:=managedLaneConfig{PipelineReleases:true}
 if validAdmissionPolicy(l){t.Fatal("pipeline without retry admitted")}
 l.AdmissionWaitMS=100;l.AdmissionRetryMS=10
 if !validAdmissionPolicy(l){t.Fatal("valid pipeline policy rejected")}
}

func TestPassiveLifecycleDoesNotInventCoverage(t *testing.T){
 l:=newManagedLifecycle(time.Now().UTC(),"observations","health")
 l.set("observations",healthhistory.ProducerRunning)
 l.set("conntrack",healthhistory.ProducerRunning)
 states:=l.snapshot(func(name string)sender.PressureStats{
  if name!="observations"&&name!="health"{t.Fatalf("disabled lane queried: %s",name)}
  return sender.PressureStats{}
 })
 if len(states)!=2||states[0].Stream!="observations"||states[1].Stream!="health"{t.Fatal(states)}
}
