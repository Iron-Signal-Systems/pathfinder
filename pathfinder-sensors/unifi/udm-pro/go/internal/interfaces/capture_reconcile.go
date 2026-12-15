package interfaces

import (
 "errors"
 "sort"
)

// WorkerSpec holds only state required by the existing Ethernet decoder.
// Changes to addresses alone do not require a capture socket restart.
type WorkerSpec struct{
 Name string
 Index int
 MTU int
 MAC string
 Kind string
 Master string
 Parent string
 VLANID int
 AssociatedVLANID int
}
type WorkerChanges struct{
 Start []WorkerSpec
 Stop []WorkerSpec
 Keep []WorkerSpec
}

// ReconcileEthernetWorkers is a deterministic plan, not worker execution.
// Retire obsolete workers before starting replacements. Unknown hardware
// type is ineligible; the caller must report the associated coverage gap.
func ReconcileEthernetWorkers(current []WorkerSpec,links []CaptureLink,maxWorkers int)(WorkerChanges,error){
 var changes WorkerChanges
 if maxWorkers<1||maxWorkers>4096{return changes,errors.New("invalid maximum capture workers")}
 decisions,err:=PlanEthernetCapture(links)
 if err!=nil{return changes,err}
 desired:=map[int]WorkerSpec{}
 old:=map[int]WorkerSpec{}
 byIndex:=map[int]Interface{}
 for _,l:=range links{byIndex[l.Interface.Index]=l.Interface}
 for _,d:=range decisions{
  if !d.Eligible{continue}
  i:=byIndex[d.Index]
  desired[i.Index]=WorkerSpec{Name:i.Name,Index:i.Index,MTU:i.MTU,MAC:i.HardwareAddr,Kind:i.Kind,Master:i.Master,Parent:i.Parent,VLANID:i.VLANID,AssociatedVLANID:i.AssociatedVLANID}
 }
 if len(desired)>maxWorkers{return changes,errors.New("eligible interface count exceeds configured maximum; coverage cannot be complete")}
 names:=map[string]bool{}
 for _,w:=range current{
  if w.Index<=0||w.Name==""||names[w.Name]{return changes,errors.New("invalid existing capture workers")}
  if _,ok:=old[w.Index];ok{return changes,errors.New("duplicate existing capture worker index")}
  names[w.Name]=true;old[w.Index]=w
 }
 for index,w:=range old{
  if d,ok:=desired[index];ok&&w==d{changes.Keep=append(changes.Keep,w)}else{changes.Stop=append(changes.Stop,w)}
 }
 for index,w:=range desired{if prev,ok:=old[index];!ok||prev!=w{changes.Start=append(changes.Start,w)}}
 for _,list:=range [][]WorkerSpec{changes.Start,changes.Stop,changes.Keep}{
  sort.Slice(list,func(i,j int)bool{return list[i].Index<list[j].Index})
 }
 return changes,nil
}
