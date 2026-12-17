package sensorc1

import (
 "context"
 "testing"

 "github.com/jackc/pgx/v5"
)

func TestRetainedReclamationRejectsLegacyMode(t *testing.T){
 e:=RunRetainedStage(context.Background(),RetainedStageOptions{Live:LiveOptions{Side:"reclaim"}})
 if e==nil||e.Error()!="retained reclamation requires native slots; legacy row reclamation is disabled"{t.Fatal("legacy reclamation must fail before opening any connection",e)}
}

// Reclaim has its own scheduler, and cannot enter the A/B/C original
// dispatcher even when an otherwise valid stage owner is supplied.
func TestRetainedReadyDispatchRejectsReclaim(t *testing.T) {
 d:=relationalDispatch{
  role:relationalRoleReclaim,
  opts:relationalDispatchOptions{MaxRecords:1,MaxBytes:1,WirelessRecords:1},
  a:&relationalAStage{},
 }
 if e:=d.validate();e==nil||e.Error()!="unknown relational stage"{
  t.Fatal("READY dispatch accepted reclamation role",e)
 }
}

func TestNativeReclaimRequiresReleaseScheduler(t *testing.T) {
 // No connection or evidence access is permitted without a scheduler.
 _,e:=reclaimSlotLabPageDispatch(context.Background(),nil,LiveOptions{},relationalDispatchOptions{},nil,1,nil)
 if e==nil||e.Error()!="native reclamation requires a release scheduler"{
  t.Fatal("native discovery accepted an absent release scheduler",e)
 }
}

// The controlled PostgreSQL fixture can run a discovered release inline
// through the same generation lock/check/commit function as real release
// workers. Production always supplies the bounded pool's submit method.
func reclaimSlotLabPage(ctx context.Context,conn *pgx.Conn,o LiveOptions,opts relationalDispatchOptions,cursor *slotLabReclaimCursor,limit int)(slotLabReclaimProgress,error){
 var released slotLabReclaimProgress
 progress,e:=reclaimSlotLabPageDispatch(ctx,conn,o,opts,cursor,limit,func(slot int,generation int64)error{
  records,done,x:=tryReleaseNativeSlot(ctx,conn,slot,generation)
  if x!=nil{return x}
  if done{released.Slots++;released.Records+=records}else{released.Deferred++}
  return nil
 })
 progress.Slots+=released.Slots
 progress.Records+=released.Records
 progress.Deferred+=released.Deferred
 return progress,e
}
