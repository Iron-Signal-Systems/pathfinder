package sensorc1

import(
 "context"
 "errors"
 "fmt"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 ws "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/wirelesssor"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
)

type relationalStageRole string
const(
 relationalRoleA relationalStageRole="a"
 relationalRoleB relationalStageRole="b"
 relationalRoleC relationalStageRole="c"
 relationalRoleReclaim relationalStageRole="reclaim"
)
type relationalDispatchOptions struct{
 ReadyRoot,BRoot,CRoot,Contract string
 MaxRecords,MaxBytes,WirelessRecords int
}
// Candidate dispatch is single-owner and single-stage. Queue admission
// must come from the existing discovery/worker scheduler. No new polling
// loop, cross-stage database connection, or automatic live activation.
type relationalDispatch struct{
 role relationalStageRole
 opts relationalDispatchOptions
 a *relationalAStage
 b *relationalBStage
 c *relationalCStage
 reclaim *relationalAReclaimer
}
type relationalDispatchResult struct{Records int64;Replay bool}
func(d *relationalDispatch)validate()error{
 if d==nil{return errors.New("missing relational dispatch")}
 o:=d.opts
 if o.MaxRecords<1||o.MaxRecords>liveProjectionRecords||o.MaxBytes<1||o.MaxBytes>liveProjectionSourceBytes||o.WirelessRecords<1||o.WirelessRecords>ws.MaxRecords{return errors.New("invalid dispatch limits")}
 owners:=0
 for _,present:=range []bool{d.a!=nil,d.b!=nil,d.c!=nil,d.reclaim!=nil}{if present{owners++}}
 if owners!=1{return errors.New("exactly one stage owner required")}
 switch d.role{
 case relationalRoleA:if d.a==nil{return errors.New("A owner required")}
 case relationalRoleB:if d.b==nil{return errors.New("B owner required")}
 case relationalRoleC:if d.c==nil{return errors.New("C owner required")}
 case relationalRoleReclaim:if d.reclaim==nil{return errors.New("reclaimer required")}
 default:return errors.New("unknown relational stage")
 }
 return sensoringest.CheckCorrelationPublicationRoots(o.ReadyRoot,o.BRoot,o.CRoot,o.Contract)
}
// A scheduler may retry the exact original after interruption. Return
// success only after this stage's existing durable boundary, never a
// synthetic success merely because an item entered a worker queue.
func(d *relationalDispatch)process(ctx context.Context,key string,sensor LiveSensor)(relationalDispatchResult,error){
 var zero relationalDispatchResult
 if ctx==nil{return zero,errors.New("missing dispatch context")}
 if e:=ctx.Err();e!=nil{return zero,e}
 if e:=d.validate();e!=nil{return zero,e}
 o:=d.opts
 var meta sensoringest.ReadyReceipt;var e error
 if d.role==relationalRoleReclaim||d.role==relationalRoleB{meta,e=readReclaimReceipt(o.ReadyRoot,key)}else{meta,e=sensoringest.ReadReadyReceipt(o.ReadyRoot,key)}
 if e!=nil{return zero,e}
 if meta.SensorID!=sensor.SensorID||!safeID.MatchString(sensor.SensorID)||!uuidPattern.MatchString(sensor.SensorUUID){return zero,errors.New("dispatch sensor identity mismatch")}
 switch d.role{
 case relationalRoleA:
  var replay bool
  switch string(meta.Stream){
  case "wifi":replay,e=commitRelationalAWireless[w.WiFiFacts](ctx,d.a,o.ReadyRoot,key,sensor,o.WirelessRecords)
  case "bluetooth_classic":replay,e=commitRelationalAWireless[w.ClassicFacts](ctx,d.a,o.ReadyRoot,key,sensor,o.WirelessRecords)
  case "bluetooth_le":replay,e=commitRelationalAWireless[w.LEFacts](ctx,d.a,o.ReadyRoot,key,sensor,o.WirelessRecords)
  default:
   var result localBulkCommitResult
   result,e=d.a.commit(ctx,o.ReadyRoot,key,sensor,o.MaxRecords,o.MaxBytes)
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
 case relationalRoleReclaim:
  result,e:=d.reclaim.reclaim(ctx,o.ReadyRoot,o.BRoot,o.CRoot,key,o.Contract,sensor)
  if e!=nil{return zero,e};return relationalDispatchResult{Records:result.Removed,Replay:result.Replay},nil
 }
 return zero,fmt.Errorf("unmapped dispatch role %s",d.role)
}
