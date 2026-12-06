//go:build linux

package main

import(
 "sync"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/healthhistory"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/sender"
)
type managedLifecycle struct{
 mu sync.Mutex
 states map[string]healthhistory.ProducerLifecycle
}
func newManagedLifecycle(now time.Time, enabled ...string)*managedLifecycle{
 if len(enabled)==0{enabled=managedStreams}
 l:=&managedLifecycle{states:make(map[string]healthhistory.ProducerLifecycle,4)}
 for _,name:=range enabled{l.states[name]=healthhistory.ProducerLifecycle{Stream:name,State:healthhistory.ProducerStarting,Since:now}}
 return l
}
func(l *managedLifecycle)set(name,state string){
 l.mu.Lock();defer l.mu.Unlock()
 old,ok:=l.states[name];if !ok||old.State==healthhistory.ProducerFailed||old.State==state{return}
 if old.State==healthhistory.ProducerStopped&&state!=healthhistory.ProducerFailed{return}
 old.State=state;old.Since=time.Now().UTC();l.states[name]=old
}
func(l *managedLifecycle)snapshot(pressure func(string)sender.PressureStats)[]healthhistory.ProducerLifecycle{
 l.mu.Lock();defer l.mu.Unlock()
 out:=make([]healthhistory.ProducerLifecycle,0,4)
 for _,name:=range managedStreams{
  v,ok:=l.states[name];if !ok{continue};p:=pressure(name);v.PressureRetries=p.Retries;v.PressureExpired=p.Expired;out=append(out,v)
 }
 return out
}
