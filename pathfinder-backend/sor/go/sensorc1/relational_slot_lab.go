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

// Internal candidate helpers only: no production config or activation.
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
func reserveSlotLab(ctx context.Context,tx pgx.Tx,batch,pin string,target int64)(string,error){
 var slot int;var generation int64
 if e:=tx.QueryRow(ctx,"SELECT slot_id,generation FROM pathfinder_slot_lab.reserve_native($1::uuid,$2,$3)",batch,pin,target).Scan(&slot,&generation);e!=nil{if errors.Is(e,pgx.ErrNoRows){return "",errSlotLabCapacity};return "",e}
 return slotLabSchema(slot,generation)
}

// A durable assignment, not a caller-provided schema. No assignment
// means legacy staging; an already released native original never routes
// back to a reused slot.
type slotLabAssignment struct{slot int;generation int64;released bool}
func lookupSlotLab(ctx context.Context,conn *pgx.Conn,meta sensoringest.ReadyReceipt,sensor LiveSensor)(slotLabAssignment,error){
 var a slotLabAssignment
 proof,e:=sensoringest.VerificationProof(meta);if e!=nil{return a,e}
 id:=sensorsor.ID("receiver-live-batch-v1",sensor.SensorUUID,string(meta.Stream),meta.BatchID)
 var pin string;var count int64
 // Resolve the storage choice and A completion in ONE snapshot.
 // Missing A must defer rather than falling through to shared tables:
 // A could otherwise commit a native slot between these two reads.
 e=conn.QueryRow(ctx,`SELECT coalesce(m.slot_id,0),coalesce(m.generation,0),
 a.reclaimed_at IS NOT NULL,a.receipt_proof,a.source_records
 FROM pathfinder_a_stage.batch_completion a
 LEFT JOIN pathfinder_slot_lab.member m ON m.batch_id=a.batch_id AND m.native
 WHERE a.batch_id=$1::uuid`,id).Scan(&a.slot,&a.generation,&a.released,&pin,&count)
 if errors.Is(e,pgx.ErrNoRows){return slotLabAssignment{},errLiveOriginalNotCommitted}
 if e!=nil{return slotLabAssignment{},e}
 if pin!=strings.TrimSuffix(string(proof),"\n")||count!=int64(meta.RecordCount){return slotLabAssignment{},errors.New("slot assignment receipt conflict")}
 if a.slot==0{return slotLabAssignment{},nil}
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
func checkSlotRuntimeMode(ctx context.Context,conn *pgx.Conn,enabled bool)error{
 var present bool
 if e:=conn.QueryRow(ctx,"SELECT to_regnamespace('pathfinder_slot_lab') IS NOT NULL").Scan(&present);e!=nil{return e}
 if present!=enabled{return errors.New("slot mode must match installed staging schema on every retained service")}
 return nil
}

// Refuse a mixed or legacy epoch. A completion must have exactly one
// native assignment with the same durable pin, count and release state.
// Shared A completion metadata is retained, but never shared A evidence.
func checkNativeSlotEpoch(ctx context.Context,conn *pgx.Conn)error{
 if e:=checkSlotRuntimeMode(ctx,conn,true);e!=nil{return e}
 var mixed bool
 if e:=conn.QueryRow(ctx,`SELECT EXISTS(SELECT 1 FROM pathfinder_a_stage.batch_completion a
 LEFT JOIN pathfinder_slot_lab.member m ON m.batch_id=a.batch_id AND m.native
 WHERE m.batch_id IS NULL OR m.receipt_proof IS DISTINCT FROM a.receipt_proof
 OR m.source_records IS DISTINCT FROM a.source_records OR m.reclaimed_at IS DISTINCT FROM a.reclaimed_at)`).Scan(&mixed);e!=nil{return e}
 if mixed{return errors.New("native-only runtime refuses mixed/legacy staging epoch; initialize fresh database and custody")}
 return nil
}
