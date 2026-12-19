package sensorc1

import(
 "context"
 "errors"
 "fmt"
 "strings"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 ws "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/wirelesssor"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
 "github.com/jackc/pgx/v5"
)

// Native wireless A owns the complete original transaction; it publishes no B proof.
// Source is decoded once; bounds are derived from typed records, not
// a second header parse. All windows commit with exact receipt pin.
func commitRelationalAWireless[T w.Facts](ctx context.Context,a *relationalAStage,dir,key string,sensor LiveSensor,maxRecords int)(bool,error){
 return commitRelationalAWirelessWithReservation[T](ctx,a,dir,key,sensor,maxRecords,reserveSlotLab)
}

// Share the exact wireless COPY and conservation checks with SQL fixtures.
func commitRelationalAWirelessWithReservation[T w.Facts](ctx context.Context,a *relationalAStage,dir,key string,sensor LiveSensor,maxRecords int,reserve relationalAReservation)(bool,error){
 if ctx==nil||a==nil||a.conn==nil||reserve==nil||maxRecords<1||maxRecords>ws.MaxRecords{return false,errors.New("invalid wireless A staging worker")}
 meta,plan,e:=wirelessOriginalPlan[T](dir,key,sensor);if e!=nil{return false,e}
 proof,e:=sensoringest.VerificationProof(meta);if e!=nil{return false,e}
 pin:=strings.TrimSuffix(string(proof),"\n")
 tx,e:=a.conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.ReadCommitted});if e!=nil{return false,e};defer tx.Rollback(context.Background())
 if e=lockBulkOriginals(ctx,tx,[]sensorsor.BatchSQL{plan});e!=nil{return false,e}
 var prior string;var count int64
 e=tx.QueryRow(ctx,"SELECT receipt_proof,source_records FROM pathfinder_a_stage.batch_completion WHERE batch_id=$1::text::uuid",plan.BatchUUID).Scan(&prior,&count)
 if e==nil{
  if prior!=pin||count!=int64(meta.RecordCount){return false,errors.New("wireless A replay conflict")}
  if _,e=reserve(ctx,tx,plan.BatchUUID,pin,true);e!=nil{return false,e}
  return true,tx.Commit(ctx)
 }
 if !errors.Is(e,pgx.ErrNoRows){return false,e}
 if e=registerBulkSegment(ctx,tx,plan);e!=nil{return false,e}
 if e=registerBulkBatches(ctx,tx,[]sensorsor.BatchSQL{plan});e!=nil{return false,e}
 sourceSchema,e:=reserve(ctx,tx,plan.BatchUUID,pin,false);if e!=nil{return false,e}
 var window *ws.StageWindow[T]
 var total int;var first,last int64
 flush:=func()error{
  if window==nil||window.Len()==0{return nil}
  lo,hi:=window.Bounds()
  if total==0||lo<first{first=lo};if total==0||hi>last{last=hi}
  if x:=window.CopyInto(ctx,tx,sourceSchema);x!=nil{return x}
  total+=window.Len();window=nil;return nil
 }
 actual,e:=sensoringest.VisitReadyRecords(ctx,dir,key,func(m sensoringest.ReadyReceipt,ordinal int,raw []byte)error{
  if m!=meta{return errors.New("wireless staging receipt changed")}
  if window!=nil&&window.Len()>=maxRecords{if x:=flush();x!=nil{return x}}
  start:=func()error{var x error;window,x=ws.NewStageWindow[T](sensor.SensorUUID,plan.BatchUUID,sensor.SensorID,int64(ordinal));return x}
  if window==nil{if x:=start();x!=nil{return x}}
  if x:=window.Append(int64(ordinal),raw);errors.Is(x,ws.ErrCapacity){
   if window.Len()==0{return x};if x=flush();x!=nil{return x};if x=start();x!=nil{return x};return window.Append(int64(ordinal),raw)
  }else{return x}
 })
 if e!=nil{return false,e};if e=flush();e!=nil{return false,e}
 if actual!=meta||total!=meta.RecordCount||!time.Unix(0,first).Equal(meta.FirstObservedAt)||!time.Unix(0,last).Equal(meta.LastObservedAt){return false,errors.New("wireless A source bounds mismatch")}
 if _,e=tx.Exec(ctx,"INSERT INTO pathfinder_a_stage.batch_completion(batch_id,receipt_proof,source_records) VALUES ($1::text::uuid,$2,$3)",plan.BatchUUID,pin,meta.RecordCount);e!=nil{return false,e}
 if e=tx.Commit(ctx);e!=nil{return false,fmt.Errorf("wireless A commit uncertain: %w",e)}
 return false,nil
}
