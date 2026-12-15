package sensorc1
import(
 "context"
 "errors"
 "os"
 "strings"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "github.com/jackc/pgx/v5"
)
type relationalAReclaimer struct{conn *pgx.Conn;slotLedger bool}
type relationalAReclaimResult struct{Removed int64;Replay bool}
func prepareRelationalAReclaimer(ctx context.Context,conn *pgx.Conn)(*relationalAReclaimer,error){
 if ctx==nil||conn==nil{return nil,errors.New("missing A reclaimer")}
 var safe bool
 if e:=conn.QueryRow(ctx,"SELECT current_database()='pathfinder_c1_clone' AND current_setting('synchronous_commit')='on'").Scan(&safe);e!=nil{return nil,e}
 if !safe{return nil,errors.New("isolated durable A reclamation required")}
 var slots bool
 if e:=conn.QueryRow(ctx,"SELECT to_regnamespace('pathfinder_slot_lab') IS NOT NULL").Scan(&slots);e!=nil{return nil,e}
 if slots{
  var readable bool
  if e:=conn.QueryRow(ctx,"SELECT has_table_privilege(current_user,'pathfinder_slot_lab.member','SELECT')").Scan(&readable);e!=nil||!readable{return nil,errors.New("slot ledger present but inaccessible to legacy reclaimer")}
 }
 return &relationalAReclaimer{conn:conn,slotLedger:slots},nil
}
func readReclaimReceipt(dir,key string)(sensoringest.ReadyReceipt,error){
 r,e:=sensoringest.ReadReadyReceipt(dir,key)
 if errors.Is(e,os.ErrNotExist){r,e=sensoringest.ReadRetiredReceipt(dir,key)}
 if e==nil{e=validateRetainedObservationVersion(r)}
 return r,e
}
// Reclamation requires the actual B and C proof files AND durable SQL
// coverage. A original lock excludes replay and C merge. Receiver can
// retire first or last; no source payload is opened. Proof cleanup is a
// separate lifecycle step and must wait for both authorities.
func(a *relationalAReclaimer)reclaim(ctx context.Context,dir,broot,croot,key,contract string,sensor LiveSensor)(relationalAReclaimResult,error){
 var zero relationalAReclaimResult
 if ctx==nil||a==nil||a.conn==nil{return zero,errors.New("missing A reclaimer")}
 if e:=sensoringest.CheckCorrelationPublicationRoots(dir,broot,croot,contract);e!=nil{return zero,e}
 meta,e:=readReclaimReceipt(dir,key);if e!=nil{return zero,e}
 if meta.SensorID!=sensor.SensorID||!safeID.MatchString(sensor.SensorID)||!uuidPattern.MatchString(sensor.SensorUUID){return zero,errors.New("A reclamation sensor identity mismatch")}
 bproof,e:=sensoringest.ReadCorrelationVerificationProof(broot,key,meta);if e!=nil{return zero,e}
 cproof,e:=sensoringest.ReadCorrelationCompletion(croot,key,meta,contract);if e!=nil{return zero,e}
 pin:=strings.TrimSuffix(string(bproof),"\n")
 batch:=sensorsor.ID("receiver-live-batch-v1",sensor.SensorUUID,string(meta.Stream),meta.BatchID)
 plan:=sensorsor.BatchSQL{SensorUUID:sensor.SensorUUID,Stream:string(meta.Stream),WireBatchID:meta.BatchID,BatchUUID:batch}
 tx,e:=a.conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.ReadCommitted});if e!=nil{return zero,e};defer tx.Rollback(context.Background())
 if e=lockBulkOriginals(ctx,tx,[]sensorsor.BatchSQL{plan});e!=nil{return zero,e}
 if a.slotLedger{
  var nativePending bool
  if e=tx.QueryRow(ctx,"SELECT EXISTS(SELECT 1 FROM pathfinder_slot_lab.member WHERE batch_id=$1::uuid AND native AND reclaimed_at IS NULL)",batch).Scan(&nativePending);e!=nil{return zero,e}
  if nativePending{return zero,errors.New("slot-owned original requires slot reclamation")}
 }
 disposition,e:=readCommittedDisposition(ctx,tx,meta,key,contract,sensor,pin,batch);if e!=nil{return zero,e}
 if disposition!=cproof.CorrelationDisposition{return zero,errors.New("A reclamation C proof differs from SQL")}
 var result relationalAReclaimResult
 if e=tx.QueryRow(ctx,"SELECT removed_records,already_reclaimed FROM pathfinder_a_stage.reclaim_committed($1::uuid,$2,$3,$4,$5,$6,$7,$8,$9)",batch,pin,contract,disposition.SummarizedRecords,disposition.IndividualRecords,disposition.ExpiredRecords,disposition.SourceReports,disposition.RetainedReports,disposition.ExpiredReports).Scan(&result.Removed,&result.Replay);e!=nil{return zero,e}
 if result.Replay&&result.Removed!=0||!result.Replay&&result.Removed!=int64(meta.RecordCount){return zero,errors.New("A reclamation count mismatch")}
 if e=tx.Commit(ctx);e!=nil{return zero,e};return result,nil
}
