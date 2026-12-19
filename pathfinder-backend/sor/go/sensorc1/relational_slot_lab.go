package sensorc1

import (
 "context"
 "errors"
 "fmt"
 "strconv"
 "strings"
 "time"
 "github.com/jackc/pgx/v5"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
)

// Native stages use these bounded storage identifiers.
// Identifiers derive from bounded numeric slots, never sensor data.
func slotLabSchema(slot int,generation int64)(string,error){
 if slot<1||slot>32||generation<1{return "",errors.New("invalid slot generation")}
 return fmt.Sprintf("pathfinder_slot_lab_%d",slot),nil
}
func checkSlotLabMember(ctx context.Context,tx pgx.Tx,batch,pin string,slot int,generation int64)error{
 var ok bool
 e:=tx.QueryRow(ctx,`SELECT EXISTS(SELECT 1 FROM pathfinder_slot_lab.member m
 JOIN pathfinder_slot_lab.slot s ON s.id=m.slot_id AND s.generation=m.generation
 WHERE m.batch_id=$1::uuid AND m.receipt_proof=$2 AND m.slot_id=$3 AND m.generation=$4
 AND m.reclaimed_at IS NULL AND s.state IN('open','sealed'))`,batch,pin,slot,generation).Scan(&ok)
 if e!=nil{return e}
 if !ok{return errors.New("slot membership or generation mismatch")}
 return nil
}
func releaseSlotLabLease(conn *pgx.Conn,slot int){
 ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
 var unlocked bool
 if e:=conn.QueryRow(ctx,"SELECT pg_advisory_unlock_shared(731942,$1)",slot).Scan(&unlocked);e!=nil||!unlocked{
  _=conn.Close(ctx)
 }
}

// Restrict COPY routing to the exact pre-provisionable identifiers.
func validSlotLabSchema(schema string)bool{
 const prefix="pathfinder_slot_lab_"
 if !strings.HasPrefix(schema,prefix){return false}
 n,e:=strconv.Atoi(strings.TrimPrefix(schema,prefix))
 return e==nil&&n>=1&&n<=32&&schema==prefix+strconv.Itoa(n)
}
var errSlotLabCapacity=errors.New("no available staging slot")
// Native A always uses the manager's fixed one-million-record bound.
// Replay validates the durable assignment but never returns a COPY target.
func reserveSlotLab(ctx context.Context,tx pgx.Tx,batch,pin string,replay bool)(string,error){
 var slot int;var generation int64
 if e:=tx.QueryRow(ctx,"SELECT slot_id,generation FROM pathfinder_slot_lab.reserve_native($1::uuid,$2,$3,$4)",batch,pin,int64(1000000),replay).Scan(&slot,&generation);e!=nil{if !replay&&errors.Is(e,pgx.ErrNoRows){return "",errSlotLabCapacity};return "",e}
 schema,e:=slotLabSchema(slot,generation);if e!=nil{return "",e}
 if replay{return "",nil}
 return schema,nil
}

// A durable native assignment, not a caller-provided schema. A committed
// original without native membership is not eligible for live processing;
// an already released native original never routes to a reused slot.
type slotLabAssignment struct{slot int;generation int64;released bool}
func lookupSlotLab(ctx context.Context,conn *pgx.Conn,meta sensoringest.ReadyReceipt,sensor LiveSensor)(slotLabAssignment,error){
 var a slotLabAssignment
 proof,e:=sensoringest.VerificationProof(meta);if e!=nil{return a,e}
 id:=sensorsor.ID("receiver-live-batch-v1",sensor.SensorUUID,string(meta.Stream),meta.BatchID)
 var pin string;var count int64
 // Resolve native membership and A completion in one snapshot.
 // Missing A defers; missing membership for committed A fails closed.
 e=conn.QueryRow(ctx,`SELECT coalesce(m.slot_id,0),coalesce(m.generation,0),
 a.reclaimed_at IS NOT NULL,a.receipt_proof,a.source_records
 FROM pathfinder_a_stage.batch_completion a
 LEFT JOIN pathfinder_slot_lab.member m ON m.batch_id=a.batch_id AND m.native
 WHERE a.batch_id=$1::uuid`,id).Scan(&a.slot,&a.generation,&a.released,&pin,&count)
 if errors.Is(e,pgx.ErrNoRows){return slotLabAssignment{},errLiveOriginalNotCommitted}
 if e!=nil{return slotLabAssignment{},e}
 if pin!=strings.TrimSuffix(string(proof),"\n")||count!=int64(meta.RecordCount){return slotLabAssignment{},errors.New("slot assignment receipt conflict")}
 if a.slot==0{return slotLabAssignment{},errors.New("committed original has no native slot membership")}
 if _,e=slotLabSchema(a.slot,a.generation);e!=nil{return slotLabAssignment{},e}
 return a,nil
}

// This operation can seal/activate only existing physical slots. No DDL.
func manageNativeSlots(ctx context.Context,conn *pgx.Conn,records,bytes int64)error{
 var sealed,activated int;var blocked bool
 if e:=conn.QueryRow(ctx,"SELECT sealed,activated,blocked FROM pathfinder_slot_lab.manage_native($1,$2)",records,bytes).Scan(&sealed,&activated,&blocked);e!=nil{return e}
 if sealed>0||activated>0||blocked{fmt.Printf("PATHFINDER_RETAINED_SLOT_MANAGE sealed=%d activated=%d blocked=%t\n",sealed,activated,blocked)}
 return nil
}
// Every independently opened runtime connection requires the native ledger.
func requireNativeSlotSchema(ctx context.Context,conn *pgx.Conn)error{
 var present,replayContract bool
 if e:=conn.QueryRow(ctx,"SELECT to_regnamespace('pathfinder_slot_lab') IS NOT NULL,CASE WHEN to_regnamespace('pathfinder_slot_lab') IS NOT NULL THEN to_regprocedure('pathfinder_slot_lab.reserve_native(uuid,text,bigint,boolean)') IS NOT NULL ELSE false END").Scan(&present,&replayContract);e!=nil{return e}
 if !present{return errors.New("native staging schema required on every retained service")}
 if !replayContract{return errors.New("native A replay membership contract required on every retained service")}
 return nil
}
