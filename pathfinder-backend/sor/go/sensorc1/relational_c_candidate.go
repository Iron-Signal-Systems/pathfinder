package sensorc1

import (
 "context"
 "errors"
 "strings"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "github.com/jackc/pgx/v5"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/retention"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
)

// C owns one connection and reusable per-original grouped delta table.
// Candidate reads real B proof, not a supplied caller digest or legacy
// completion. No payload reread or A reclamation.
type relationalCStage struct{conn *pgx.Conn}
type relationalCResult struct{Summarized,Individual,Expired int64;Replay bool}
func prepareRelationalCStage(ctx context.Context,conn *pgx.Conn)(*relationalCStage,error){
 if ctx==nil||conn==nil{return nil,errors.New("missing C worker")}
 var safe bool
 if e:=conn.QueryRow(ctx,"SELECT current_database()='pathfinder_c1_clone' AND current_setting('synchronous_commit')='on'").Scan(&safe);e!=nil{return nil,e};if !safe{return nil,errors.New("isolated durable C required")}
 if _,e:=conn.Exec(ctx,"SELECT pathfinder_c_retained.prepare_observation_worker()");e!=nil{return nil,e}
 for _,q:=range []string{"SELECT pathfinder_c_retained.prepare_sensor_wifi_worker()","SELECT pathfinder_c_retained.prepare_sensor_bt_classic_worker()","SELECT pathfinder_c_retained.prepare_sensor_ble_worker()"}{if _,e:=conn.Exec(ctx,q);e!=nil{return nil,e}}
 return &relationalCStage{conn:conn},nil
}
func(c *relationalCStage)commit(ctx context.Context,dir,broot,key string,sensor LiveSensor)(relationalCResult,error){
 return c.commitInSlot(ctx,dir,broot,key,sensor,0,0)
}
func(c *relationalCStage)commitInSlot(ctx context.Context,dir,broot,key string,sensor LiveSensor,slot int,generation int64)(relationalCResult,error){
 var result relationalCResult
 if ctx==nil||c==nil||c.conn==nil{return result,errors.New("missing C worker")}
 meta,e:=sensoringest.ReadReadyReceipt(dir,key);if e!=nil{return result,e}
 var plan sensorsor.BatchSQL
 switch string(meta.Stream){
 case "wifi":_,plan,e=wirelessOriginalPlan[w.WiFiFacts](dir,key,sensor)
 case "bluetooth_classic":_,plan,e=wirelessOriginalPlan[w.ClassicFacts](dir,key,sensor)
 case "bluetooth_le":_,plan,e=wirelessOriginalPlan[w.LEFacts](dir,key,sensor)
 default:plan,e=liveOriginalPlan(meta,key,sensor)
 }
 if e!=nil{return result,e}
 var query string
 switch {
 case plan.Stream=="observations"&&plan.SchemaVersion=="7":query="SELECT summarized,individual,expired,replay FROM pathfinder_c_retained.commit_v7($1::text::uuid,$2)"
 case plan.Stream=="conntrack"&&plan.SchemaVersion=="1",plan.Stream=="identity"&&plan.SchemaVersion=="1",plan.Stream=="health"&&plan.SchemaVersion=="2":query="SELECT summarized,individual,expired,replay FROM pathfinder_c_retained.commit_individual($1::text::uuid,$2)"
 case (plan.Stream=="wifi"||plan.Stream=="bluetooth_classic"||plan.Stream=="bluetooth_le")&&plan.SchemaVersion=="1":query="SELECT summarized,individual,expired,replay FROM pathfinder_c_retained.commit_wireless($1::text::uuid,$2)"
 default:return result,errors.New("unmapped C candidate source")
 }
 proof,e:=sensoringest.ReadCorrelationVerificationProof(broot,key,meta);if e!=nil{return result,e}
 tx,e:=c.conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.ReadCommitted});if e!=nil{return result,e};defer tx.Rollback(context.Background())
 if _,e=tx.Exec(ctx,"SELECT pg_advisory_xact_lock_shared(hashtextextended($1,0))",retention.RetainedMaintenanceKey);e!=nil{return result,e}
 if e=lockBulkOriginals(ctx,tx,[]sensorsor.BatchSQL{plan});e!=nil{return result,e}
 pin:=strings.TrimSuffix(string(proof),"\n")
 if slot!=0{
  schema,x:=slotLabSchema(slot,generation);if x!=nil{return result,x}
  if plan.Stream!="observations"||plan.SchemaVersion!="7"{return result,errors.New("slot lab supports V7 observations only")}
  if _,e=tx.Exec(ctx,"SELECT pg_advisory_xact_lock_shared(731942,$1)",slot);e!=nil{return result,e}
  if e=checkSlotLabMember(ctx,tx,plan.BatchUUID,pin,slot,generation);e!=nil{return result,e}
  query="SELECT summarized,individual,expired,replay FROM "+schema+".commit_v7($1::text::uuid,$2)"
 }
 if e=tx.QueryRow(ctx,query,plan.BatchUUID,pin).Scan(&result.Summarized,&result.Individual,&result.Expired,&result.Replay);e!=nil{return relationalCResult{},e}
 if result.Summarized<0||result.Individual<0||result.Expired<0||result.Expired>int64(meta.RecordCount)||result.Individual>int64(meta.RecordCount)-result.Expired||result.Summarized!=int64(meta.RecordCount)-result.Individual-result.Expired{return relationalCResult{},errors.New("C primary count mismatch")}
 if e=tx.Commit(ctx);e!=nil{return relationalCResult{},e};return result,nil
}
