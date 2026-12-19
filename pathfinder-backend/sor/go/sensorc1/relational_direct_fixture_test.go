package sensorc1

import (
 "context"
 "errors"
 "fmt"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/retention"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
 "github.com/jackc/pgx/v5"
)

// Direct-table entry points are compiled only for disposable SQL regression
// tests. They share the retained transaction, comparison, and proof bodies;
// no production worker can select a direct-table storage mode.
func directFixtureReservation(_ context.Context,_ pgx.Tx,_,_ string,replay bool)(string,error){
 if replay{return "",nil}
 return "pathfinder_a_stage",nil
}

func(a *relationalAStage)commitDirectFixture(ctx context.Context,dir,key string,sensor LiveSensor,maxRecords,maxBytes int)(localBulkCommitResult,error){
 return a.commitWithReservation(ctx,dir,key,sensor,maxRecords,maxBytes,directFixtureReservation)
}

func commitRelationalAWirelessDirectFixture[T w.Facts](ctx context.Context,a *relationalAStage,dir,key string,sensor LiveSensor,maxRecords int)(bool,error){
 return commitRelationalAWirelessWithReservation[T](ctx,a,dir,key,sensor,maxRecords,directFixtureReservation)
}

func(v *relationalBStage)verify(ctx context.Context,dir,key string,sensor LiveSensor,maxRecords,maxBytes int)(sensoringest.ReadyReceipt,error){
 return v.verifyFrom(ctx,dir,key,sensor,maxRecords,maxBytes,"pathfinder_a_stage",0,0)
}

func verifyRelationalBWireless[T w.Facts](ctx context.Context,v *relationalBStage,dir,key string,sensor LiveSensor,maxRecords int)(sensoringest.ReadyReceipt,error){
 return verifyRelationalBWirelessFrom[T](ctx,v,dir,key,sensor,maxRecords,"pathfinder_a_stage",0,0)
}

func(v *relationalBStage)verifyAndPublish(ctx context.Context,dir,root,key string,sensor LiveSensor,maxRecords,maxBytes int)error{
 if done,e:=v.reclaimedProof(ctx,dir,root,key,sensor);e!=nil||done{return e}
 r,e:=v.verify(ctx,dir,key,sensor,maxRecords,maxBytes);if e!=nil{return e}
 return publishStageB(ctx,dir,root,key,r)
}
func verifyAndPublishStageWireless[T w.Facts](ctx context.Context,v *relationalBStage,dir,root,key string,sensor LiveSensor,maxRecords int)error{
 if done,e:=v.reclaimedProof(ctx,dir,root,key,sensor);e!=nil||done{return e}
 r,e:=verifyRelationalBWireless[T](ctx,v,dir,key,sensor,maxRecords);if e!=nil{return e}
 return publishStageB(ctx,dir,root,key,r)
}

func(c *relationalCStage)commit(ctx context.Context,dir,broot,key string,sensor LiveSensor)(relationalCResult,error){
 return c.commitFrom(ctx,dir,broot,key,sensor,"pathfinder_c_retained",0,0)
}

func(c *relationalCStage)commitAndPublish(ctx context.Context,dir,broot,croot,key,contract string,sensor LiveSensor)(relationalCResult,error){
 return c.commitAndPublishFrom(ctx,dir,broot,croot,key,contract,sensor,"pathfinder_c_retained",0,0)
}

// Native lifecycle fixtures also need controlled COMMIT-before-publication
// to assert restart recovery. Live C always uses commitAndPublishInSlot.
func(c *relationalCStage)commitInSlot(ctx context.Context,dir,broot,key string,sensor LiveSensor,slot int,generation int64)(relationalCResult,error){
 schema,e:=slotLabSchema(slot,generation);if e!=nil{return relationalCResult{},e}
 return c.commitFrom(ctx,dir,broot,key,sensor,schema,slot,generation)
}

// Test-only direct-table dispatcher. The continuous runtime never calls this.
func(d *relationalDispatch)processDirectFixture(ctx context.Context,key string,sensor LiveSensor)(relationalDispatchResult,error){
 var zero relationalDispatchResult
 meta,e:=d.dispatchReceipt(ctx,key,sensor);if e!=nil{return zero,e}
 o:=d.opts
 switch d.role{
 case relationalRoleA:
  var replay bool
  switch string(meta.Stream){
  case "wifi":replay,e=commitRelationalAWirelessDirectFixture[w.WiFiFacts](ctx,d.a,o.ReadyRoot,key,sensor,o.WirelessRecords)
  case "bluetooth_classic":replay,e=commitRelationalAWirelessDirectFixture[w.ClassicFacts](ctx,d.a,o.ReadyRoot,key,sensor,o.WirelessRecords)
  case "bluetooth_le":replay,e=commitRelationalAWirelessDirectFixture[w.LEFacts](ctx,d.a,o.ReadyRoot,key,sensor,o.WirelessRecords)
  default:
   var result localBulkCommitResult
   result,e=d.a.commitDirectFixture(ctx,o.ReadyRoot,key,sensor,o.MaxRecords,o.MaxBytes)
   replay=result.ReplayedBatches==1
  }
  if e!=nil{return zero,e};return relationalDispatchResult{Records:int64(meta.RecordCount),Replay:replay},nil
 case relationalRoleB:
  switch string(meta.Stream){
  case "wifi":e=verifyAndPublishStageWireless[w.WiFiFacts](ctx,d.b,o.ReadyRoot,o.BRoot,key,sensor,o.WirelessRecords)
  case "bluetooth_classic":e=verifyAndPublishStageWireless[w.ClassicFacts](ctx,d.b,o.ReadyRoot,o.BRoot,key,sensor,o.WirelessRecords)
  case "bluetooth_le":e=verifyAndPublishStageWireless[w.LEFacts](ctx,d.b,o.ReadyRoot,o.BRoot,key,sensor,o.WirelessRecords)
  default:e=d.b.verifyAndPublish(ctx,o.ReadyRoot,o.BRoot,key,sensor,o.MaxRecords,o.MaxBytes)
  }
  if e!=nil{return zero,e};return relationalDispatchResult{Records:int64(meta.RecordCount)},nil
 case relationalRoleC:
  result,e:=d.c.commitAndPublish(ctx,o.ReadyRoot,o.BRoot,o.CRoot,key,o.Contract,sensor)
  if e!=nil{return zero,e};return relationalDispatchResult{Records:result.Summarized+result.Individual+result.Expired,Replay:result.Replay},nil
 }
 return zero,fmt.Errorf("unmapped dispatch role %s",d.role)
}

// The controlled direct fixture uses the same READY scanner, ownership, and
// dependency checks, but calls the isolated SQL fixture dispatcher.
type directRelationalFixtureWorker struct{ *relationalLiveWorker }

func(w *directRelationalFixtureWorker)process(ctx context.Context,key string,r sensoringest.ReadyReceipt)(bool,error){
 sensor,ready,e:=w.ready(ctx,key,r);if e!=nil||!ready{return false,e}
 _,e=w.dispatch.processDirectFixture(ctx,key,sensor)
 if w.dispatch.role==relationalRoleB&&errors.Is(e,errLiveOriginalNotCommitted){return false,nil}
 if w.dispatch.role==relationalRoleC&&retention.IsRetainedPartitionMissing(e){return false,nil}
 return e==nil,e
}
