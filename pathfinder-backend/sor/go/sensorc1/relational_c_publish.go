package sensorc1

import(
 "context"
 "errors"
 "strings"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
)

// publishCommitted performs a separate committed read, never publishes
// provisional transaction results. A restart after COMMIT but before the
// fsync may call this directly; no repeat C merge or original payload read.
// The configured contract is pinned by the receiver epoch, not inferred
// from an arbitrary completion row.
func(c *relationalCStage)publishCommitted(ctx context.Context,dir,broot,croot,key,contract string,sensor LiveSensor)error{
 if ctx==nil||c==nil||c.conn==nil{return errors.New("missing C publication worker")}
 if e:=sensoringest.CheckCorrelationPublicationRoots(dir,broot,croot,contract);e!=nil{return e}
 meta,e:=sensoringest.ReadReadyReceipt(dir,key);if e!=nil{return e}
 if meta.SensorID!=sensor.SensorID||!safeID.MatchString(sensor.SensorID)||!uuidPattern.MatchString(sensor.SensorUUID){return errors.New("C publication sensor identity mismatch")}
 proof,e:=sensoringest.ReadCorrelationVerificationProof(broot,key,meta);if e!=nil{return e}
 batch:=sensorsor.ID("receiver-live-batch-v1",sensor.SensorUUID,string(meta.Stream),meta.BatchID)
 var count,summary,individual int64
 // Both the exact original metadata and the coverage contract must match.
 // No reliance on old C relationship-only coverage or A completion alone.
 e=c.conn.QueryRow(ctx,`SELECT c.source_records,c.summarized_records,c.individual_records
 FROM pathfinder_c_retained.batch_completion c JOIN pathfinder.sensor_batch b USING(batch_id)
 WHERE c.batch_id=$1::uuid AND c.receipt_proof=$2 AND c.contract_sha256=$3
 AND c.contract_sha256=pathfinder_c_retained.retained_contract()
 AND b.sensor_id=$4::uuid AND b.stream=$5 AND b.schema_version=$6 AND b.wire_batch_id=$7
 AND b.payload_sha256=$8 AND b.payload_bytes=$9 AND b.record_count=c.source_records
 AND b.preserved_at=$10 AND b.custody_reference=$11
 AND (b.stream NOT IN ('wifi','bluetooth_classic','bluetooth_le') OR EXISTS(
 SELECT 1 FROM pathfinder_c_retained.wireless_reports w WHERE w.batch_id=b.batch_id))`,
 batch,strings.TrimSuffix(string(proof),"\n"),contract,sensor.SensorUUID,string(meta.Stream),meta.SchemaVersion,meta.BatchID,meta.SHA256,int64(meta.PayloadBytes),localPGTime(meta.PreservedAt),receiverBatchReference(key)).Scan(&count,&summary,&individual)
 if e!=nil{return e}
 if count!=int64(meta.RecordCount)||individual<0||individual>count||summary!=count-individual{return errors.New("C publication conservation mismatch")}
 current,e:=sensoringest.ReadReadyReceipt(dir,key);if e!=nil{return e}
 if current!=meta{return errors.New("C publication receipt changed")}
 if e=ctx.Err();e!=nil{return e}
 return sensoringest.PublishCorrelationCompletion(croot,meta,contract,summary,individual)
}

func(c *relationalCStage)commitAndPublish(ctx context.Context,dir,broot,croot,key,contract string,sensor LiveSensor)(relationalCResult,error){
 // Check configured epoch before processing; unknown contract cannot
 // create data or authorize cleanup.
 if e:=sensoringest.CheckCorrelationPublicationRoots(dir,broot,croot,contract);e!=nil{return relationalCResult{},e}
 if c==nil||c.conn==nil{return relationalCResult{},errors.New("missing C worker")}
 var actual string
 if e:=c.conn.QueryRow(ctx,"SELECT pathfinder_c_retained.retained_contract()").Scan(&actual);e!=nil{return relationalCResult{},e}
 if actual!=contract{return relationalCResult{},errors.New("C contract mismatch")}
 result,e:=c.commit(ctx,dir,broot,key,sensor);if e!=nil{return result,e}
 // Failure here leaves durable C data and original custody intact.
 // Retry publication against committed coverage.
 return result,c.publishCommitted(ctx,dir,broot,croot,key,contract,sensor)
}
