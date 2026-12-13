package sensorc1

import (
 "context"
 "errors"
 "fmt"
 "strconv"
 "strings"
 "time"
 "github.com/jackc/pgx/v5"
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
func reserveSlotLab(ctx context.Context,tx pgx.Tx,batch,pin string,target int64)(string,error){
 var slot int;var generation int64
 if e:=tx.QueryRow(ctx,"SELECT slot_id,generation FROM pathfinder_slot_lab.reserve($1::uuid,$2,$3,true)",batch,pin,target).Scan(&slot,&generation);e!=nil{return "",e}
 return slotLabSchema(slot,generation)
}
