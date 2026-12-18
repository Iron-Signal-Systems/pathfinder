package sensorc1
import(
 "context"
 "errors"
 "strings"
 "time"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 ws "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/wirelesssor"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
 "github.com/jackc/pgx/v5"
)
func verifyRelationalBWirelessInSlot[T w.Facts](ctx context.Context,v *relationalBStage,dir,key string,sensor LiveSensor,maxRecords,slot int,generation int64)(sensoringest.ReadyReceipt,error){
 schema,e:=slotLabSchema(slot,generation);if e!=nil{return sensoringest.ReadyReceipt{},e}
 return verifyRelationalBWirelessFrom[T](ctx,v,dir,key,sensor,maxRecords,schema,slot,generation)
}

// Share the independent typed readback with the direct-table SQL fixture.
func verifyRelationalBWirelessFrom[T w.Facts](ctx context.Context,v *relationalBStage,dir,key string,sensor LiveSensor,maxRecords int,sourceSchema string,slot int,generation int64)(sensoringest.ReadyReceipt,error){
 var zero sensoringest.ReadyReceipt
 if ctx==nil||v==nil||v.conn==nil||maxRecords<1||maxRecords>ws.MaxRecords{return zero,errors.New("invalid wireless B staging worker")}
 meta,plan,e:=wirelessOriginalPlan[T](dir,key,sensor);if e!=nil{return zero,e}
 proof,e:=sensoringest.VerificationProof(meta);if e!=nil{return zero,e};pin:=strings.TrimSuffix(string(proof),"\n")
 if slot!=0{
  if _,e=v.conn.Exec(ctx,"SELECT pg_advisory_lock_shared(731942,$1)",slot);e!=nil{return zero,e}
  defer releaseSlotLabLease(v.conn,slot)
 }
 tx,e:=v.conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.RepeatableRead,AccessMode:pgx.ReadOnly});if e!=nil{return zero,e};defer tx.Rollback(context.Background())
 if e=verifyStageMetadata(ctx,tx,plan,pin);e!=nil{return zero,e}
 if slot!=0{if e=checkSlotLabMember(ctx,tx,plan.BatchUUID,pin,slot,generation);e!=nil{return zero,e}}
 reader,e:=ws.NewStageVerifierIn[T](ctx,tx,sensor.SensorUUID,plan.BatchUUID,sensor.SensorID,int64(meta.RecordCount),sourceSchema);if e!=nil{return zero,e}
 var raw [][]byte;size:=0
 var compare func([][]byte)error
 compare=func(lines [][]byte)error{
  x:=reader.VerifyWindow(ctx,lines)
  if errors.Is(x,ws.ErrCapacity)&&len(lines)>1{m:=len(lines)/2;if x=compare(lines[:m]);x!=nil{return x};return compare(lines[m:])};return x
 }
 flush:=func()error{if len(raw)==0{return nil};if x:=compare(raw);x!=nil{return x};clear(raw);raw=raw[:0];size=0;return nil}
 actual,e:=sensoringest.VisitReadyRecords(ctx,dir,key,func(m sensoringest.ReadyReceipt,_ int,line []byte)error{
  if m!=meta||len(line)+1>ws.MaxSourceBytes{return ws.ErrReadback}
  if len(raw)>=maxRecords||size+len(line)+1>ws.MaxSourceBytes{if x:=flush();x!=nil{return x}}
  raw=append(raw,append([]byte(nil),line...));size+=len(line)+1;return nil
 })
 if e!=nil{return zero,e};if e=flush();e!=nil{return zero,e}
 lo,hi,e:=reader.Finish(ctx);if e!=nil{return zero,e}
 if actual!=meta||!time.Unix(0,lo).Equal(meta.FirstObservedAt)||!time.Unix(0,hi).Equal(meta.LastObservedAt){return zero,ws.ErrReadback}
 if e=tx.Commit(ctx);e!=nil{return zero,e};return meta,nil
}
