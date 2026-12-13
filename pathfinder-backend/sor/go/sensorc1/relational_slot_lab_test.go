package sensorc1

import (
 "context"
 "errors"
 "strings"
 "testing"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "github.com/jackc/pgx/v5"
)

// Lab bridge only. Authorization uses the same exact receiver receipt,
// independent B proof, C publication and committed SQL conservation as
// the deployed reclaimer. No runtime grants or slot routing exist yet.
// The caller must hold the original and slot generation through commit.
func authorizeSlotLab(ctx context.Context,tx pgx.Tx,opts relationalDispatchOptions,key string,sensor LiveSensor,slot int,generation int64)error{
 if e:=sensoringest.CheckCorrelationPublicationRoots(opts.ReadyRoot,opts.BRoot,opts.CRoot,opts.Contract);e!=nil{return e}
 meta,e:=readReclaimReceipt(opts.ReadyRoot,key);if e!=nil{return e}
 if meta.SensorID!=sensor.SensorID||!safeID.MatchString(sensor.SensorID)||!uuidPattern.MatchString(sensor.SensorUUID){return errors.New("slot receipt identity mismatch")}
 b,e:=sensoringest.ReadCorrelationVerificationProof(opts.BRoot,key,meta);if e!=nil{return e}
 c,e:=sensoringest.ReadCorrelationCompletion(opts.CRoot,key,meta,opts.Contract);if e!=nil{return e}
 pin:=strings.TrimSuffix(string(b),"\n")
 id:=sensorsor.ID("receiver-live-batch-v1",sensor.SensorUUID,string(meta.Stream),meta.BatchID)
 if e=lockBulkOriginals(ctx,tx,[]sensorsor.BatchSQL{{SensorUUID:sensor.SensorUUID,Stream:string(meta.Stream),WireBatchID:meta.BatchID,BatchUUID:id}});e!=nil{return e}
 d,e:=readCommittedDisposition(ctx,tx,meta,key,opts.Contract,sensor,pin,id);if e!=nil{return e}
 if d!=c.CorrelationDisposition{return errors.New("slot C proof differs from durable SQL")}
 _,e=tx.Exec(ctx,"SELECT pathfinder_slot_lab.authorize($1::uuid,$2,$3,$4)",id,slot,generation,pin)
 return e
}

// The existing acceptance test runs the real A/B/C lifecycle. Mirror
// its exact typed observation and DNS children into a lab slot solely
// to test the release boundary. This does NOT verify slot-native A/B/C.
func exerciseSlotLab(t *testing.T,ctx context.Context,conn *pgx.Conn,opts relationalDispatchOptions,key string,sensor LiveSensor,batchID string,expectPublished bool){
 t.Helper()
 tx,e:=conn.Begin(ctx);if e!=nil{t.Fatal(e)};defer tx.Rollback(context.Background())
 id:=sensorsor.ID("receiver-live-batch-v1",sensor.SensorUUID,"observations",batchID)
 var pin string
 if e=tx.QueryRow(ctx,"SELECT receipt_proof FROM pathfinder_a_stage.batch_completion WHERE batch_id=$1::uuid",id).Scan(&pin);e!=nil{t.Fatal(e)}
 var slot int;var gen int64
 if e=tx.QueryRow(ctx,"SELECT slot_id,generation FROM pathfinder_slot_lab.reserve($1::uuid,$2,1000000)",id,pin).Scan(&slot,&gen);e!=nil{t.Fatal(e)}
 // This fixture uses the first free slot; fixed identifiers prevent
 // evidence-controlled SQL. The lab transaction rolls back each trial.
 if slot!=1||gen!=1{t.Fatal("unexpected fixture slot",slot,gen)}
 if _,e=tx.Exec(ctx,"INSERT INTO pathfinder_slot_lab_1.sensor_observation SELECT * FROM pathfinder_a_stage.sensor_observation WHERE batch_id=$1::uuid",id);e!=nil{t.Fatal(e)}
 if _,e=tx.Exec(ctx,"INSERT INTO pathfinder_slot_lab_1.sensor_dns_question SELECT q.* FROM pathfinder_a_stage.sensor_dns_question q JOIN pathfinder_a_stage.sensor_observation o ON o.observation_id=q.observation_id AND o.observed_at=q.observation_at WHERE o.batch_id=$1::uuid",id);e!=nil{t.Fatal(e)}
 if _,e=tx.Exec(ctx,"SELECT pathfinder_slot_lab.seal($1,$2)",slot,gen);e!=nil{t.Fatal(e)}
 e=authorizeSlotLab(ctx,tx,opts,key,sensor,slot,gen)
 if !expectPublished{
  if e==nil{t.Fatal("unpublished C authorized slot")}
  var authorized bool
  if x:=tx.QueryRow(ctx,"SELECT authorized_at IS NOT NULL FROM pathfinder_slot_lab.member WHERE batch_id=$1::uuid",id).Scan(&authorized);x!=nil||authorized{t.Fatal("unpublished slot ledger",authorized,x)}
  return
 }
 if e!=nil{t.Fatal("real B/C slot authorization",e)}
 var removed int64
 if e=tx.QueryRow(ctx,"SELECT pathfinder_slot_lab.reclaim($1,$2)",slot,gen).Scan(&removed);e!=nil||removed!=4{t.Fatal("slot release",removed,e)}
 var left,legacy,retained int64
 if e=tx.QueryRow(ctx,"SELECT (SELECT count(*) FROM pathfinder_slot_lab_1.sensor_observation),(SELECT count(*) FROM pathfinder_a_stage.sensor_observation WHERE batch_id=$1::uuid),(SELECT source_records FROM pathfinder_c_retained.batch_completion WHERE batch_id=$1::uuid)",id).Scan(&left,&legacy,&retained);e!=nil||left!=0||legacy!=4||retained!=4{t.Fatal("slot release conservation",left,legacy,retained,e)}
}
