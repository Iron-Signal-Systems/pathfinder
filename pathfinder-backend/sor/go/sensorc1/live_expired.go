package sensorc1

import (
 "context"
 "errors"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
)

var errLiveExpiredDisposition=errors.New("C1 live: original independently verified as expired, not indexed")

// Expiry is never inferred from an A error or from receiver timestamps
// alone. B independently reads the committed admission floor and proves
// the full original, including the exact observed range. An existing
// canonical batch must always follow normal relational verification.
func(b *liveB)expireUnadmittedOriginal(ctx context.Context,key string,r sensoringest.ReadyReceipt)(bool,error){
 if !b.o.ExpirationDisposition||b.o.VerificationRoot==""||!r.HasObservedRange(){return false,nil}
 id:=sensorsor.ID("receiver-live-batch-v1",b.o.Sensor.SensorUUID,string(r.Stream),r.BatchID)
 var absent,below bool
 e:=b.v.conn.QueryRow(ctx,`SELECT NOT EXISTS(SELECT 1 FROM pathfinder.sensor_batch WHERE batch_id=$1::text::uuid),
 (SELECT admitted_from>$3::timestamptz FROM pathfinder.sensor_retention_floor WHERE stream=$2)`,id,string(r.Stream),r.LastObservedAt).Scan(&absent,&below)
 if e!=nil||!absent||!below{return false,e}
 already,e:=sensoringest.ExpirationProofPublished(b.o.VerificationRoot,key,r)
 if e!=nil||already{return already,e}
 // A no-op emitter keeps the independent source proof bounded. The
 // underlying visitor verifies full payload digest, count and range.
 plan,e:=prepareLiveRelational(ctx,b.o.Directory,key,b.o.Sensor,true,liveProjectionRecords,liveProjectionSourceBytes,func(liveProjectionChunk)error{return nil})
 if e!=nil{return false,e}
 if plan.BatchUUID!=id||!plan.Evidence.First.Equal(r.FirstObservedAt)||!plan.Evidence.Last.Equal(r.LastObservedAt)||plan.Evidence.Count!=r.RecordCount{return false,errors.New("C1 live: expired original metadata differs")}
 if !fullyExpiredAt(r.LastObservedAt,plan.Evidence.Last){return false,errors.New("C1 live: inconsistent expiration range")}
 // Recheck absence and the floor after source verification. The floor
 // only advances and its insert trigger prevents a new older batch.
 e=b.v.conn.QueryRow(ctx,`SELECT NOT EXISTS(SELECT 1 FROM pathfinder.sensor_batch WHERE batch_id=$1::text::uuid),
 (SELECT admitted_from>$3::timestamptz FROM pathfinder.sensor_retention_floor WHERE stream=$2)`,id,string(r.Stream),plan.Evidence.Last).Scan(&absent,&below)
 if e!=nil||!absent||!below{return false,e}
 if e=sensoringest.PublishExpirationProof(b.o.VerificationRoot,key,r);e!=nil{return false,e}
 return true,nil
}

// Exact original end must agree with independently computed end.
func fullyExpiredAt(receiptEnd,sourceEnd time.Time)bool{
 return !receiptEnd.IsZero()&&receiptEnd.Equal(sourceEnd)
}
