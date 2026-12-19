package sensorc1

import (
 "context"
 "os"
 "testing"

 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
 "github.com/jackc/pgx/v5"
)

// CI runs this read-only assertion before and after native provisioning.
func TestRetainedNativeSchemaRequiredPostgres(t *testing.T){
 dsn:=os.Getenv("PF_A_STAGE_DSN");if dsn==""{t.Skip("disposable PostgreSQL fixture required")}
 ctx:=context.Background()
 conn,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer conn.Close(ctx)
 e=requireNativeSlotSchema(ctx,conn)
 if os.Getenv("PF_NATIVE_SCHEMA_ABSENT")=="1"{
  if e==nil||e.Error()!="native staging schema required on every retained service"{t.Fatal("missing native schema did not fail closed",e)}
 }else{
  if e!=nil{t.Fatal(e)}
  // Roll back the catalog change: a predecessor schema cannot satisfy
  // the new runtime contract merely by having native slot tables.
  tx,x:=conn.Begin(ctx);if x!=nil{t.Fatal(x)}
  defer tx.Rollback(ctx)
  if _,x=tx.Exec(ctx,"ALTER FUNCTION pathfinder_slot_lab.reserve_native(uuid,text,bigint,boolean) RENAME TO reserve_native_fixture_absent");x!=nil{t.Fatal(x)}
  if x=requireNativeSlotSchema(ctx,conn);x==nil||x.Error()!="native A replay membership contract required on every retained service"{t.Fatal("missing replay contract did not fail closed",x)}
 }
}

// Zero or stale identities cannot select a shared-table path. These
// entry-point checks execute before any connection or receipt access.
func TestRetainedNativeEntryPointsRejectInvalidSlot(t *testing.T){
 ctx:=context.Background()
 var b *relationalBStage
 var c *relationalCStage
 sensor:=LiveSensor{}
 for _,id:=range []struct{slot int; generation int64}{{0,0},{1,0},{33,1}}{
  checks:=map[string]func()error{
   "wired B":func()error{_,e:=b.verifyInSlot(ctx,"","",sensor,1,1,id.slot,id.generation);return e},
   "wireless B":func()error{_,e:=verifyRelationalBWirelessInSlot[w.WiFiFacts](ctx,b,"","",sensor,1,id.slot,id.generation);return e},
   "C":func()error{_,e:=c.commitAndPublishInSlot(ctx,"","","","","",sensor,id.slot,id.generation);return e},
  }
  for label,check:=range checks{
   if e:=check();e==nil||e.Error()!="invalid slot generation"{t.Fatal(label,id,e)}
  }
 }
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
