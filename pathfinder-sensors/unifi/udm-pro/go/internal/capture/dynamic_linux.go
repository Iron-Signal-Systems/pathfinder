//go:build linux

package capture

import (
 "context"
 "errors"
 "fmt"
 "sync/atomic"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/interfaces"
)

func validateInterfaceMode(o Options)error{
 if o.Dynamic==nil{return nil}
 if len(o.Interfaces)!=0||len(o.SelfExclusions)!=0{return errors.New("dynamic capture cannot use fixed interface or static exclusion rules")}
 if o.WorkerEvent==nil{return errors.New("dynamic capture requires lifecycle reporting")}
 return o.Dynamic.Validate()
}
type captureInventory struct{
 links []interfaces.CaptureLink
 byName map[string]interfaces.Interface
}
func observeDynamic(ctx context.Context,o Options,sensorID string,native,candidate bool,out chan<- capturedObservation)error{
 var inventory atomic.Pointer[captureInventory]
 return interfaces.SuperviseEthernet(ctx,*o.Dynamic,func()([]interfaces.CaptureLink,error){
  links,err:=interfaces.DiscoverCaptureLinks();if err!=nil{return nil,err}
  byName:=make(map[string]interfaces.Interface,len(links))
  for _,l:=range links{byName[l.Interface.Name]=l.Interface}
  inventory.Store(&captureInventory{links:links,byName:byName})
  return links,nil
 },func(child context.Context,spec interfaces.WorkerSpec)error{
  snapshot:=inventory.Load()
  if snapshot==nil{return errors.New("capture inventory unavailable")}
  i,ok:=snapshot.byName[spec.Name]
  if !ok{return errors.New("capture interface no longer available")}
  plan,err:=interfaces.ReconcileEthernetWorkers(nil,snapshot.links,4096)
  if err!=nil{return err}
  match:=false
  for _,w:=range plan.Start{if w==spec{match=true;break}}
  if !match{return errors.New("capture interface changed before worker start")}
  // Recheck native interface identity before the socket is opened.
  actual,err:=interfaces.DiscoverCaptureLinks()
  if err!=nil{return err}
  current,err:=interfaces.ReconcileEthernetWorkers(nil,actual,4096)
  if err!=nil{return err}
  match=false
  for _,w:=range current.Start{if w==spec{match=true;break}}
  if !match{return fmt.Errorf("capture interface %s changed before bind",spec.Name)}
  if child.Err()!=nil{return child.Err()}
  localErrors:=make(chan error,1)
  captureInterface(child,i,snapshot.byName,sensorID,o.Metrics,o.SocketBufferBytes,native,candidate,o.Promiscuous,nil,out,localErrors,workerRuntime{hotplug:true,registry:o.UploadRegistry})
  select{case err:=<-localErrors:return err;default:return child.Err()}
 },o.WorkerEvent)
}
