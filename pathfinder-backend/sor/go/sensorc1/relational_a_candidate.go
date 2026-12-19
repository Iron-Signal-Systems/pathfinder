package sensorc1

import (
 "context"
 "errors"
 "fmt"
 "reflect"
 "strings"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "github.com/jackc/pgx/v5"
)

// Wired A owns one connection and one complete original per transaction.
// Stable schema checks run once per worker, not per original. DDL requires
// stopped workers; A never publishes independent B or C proof.
type relationalAStage struct{
 conn *pgx.Conn
 order []string
 schema map[string][]string
 types map[string][]uint32
}

func prepareRelationalAStage(ctx context.Context,conn *pgx.Conn)(*relationalAStage,error){
 if ctx==nil||conn==nil{return nil,errors.New("missing staging connection")}
 var safe bool
 if e:=conn.QueryRow(ctx,"SELECT current_database()='pathfinder_c1_clone' AND current_setting('synchronous_commit')='on'").Scan(&safe);e!=nil{return nil,e}
 if !safe{return nil,errors.New("isolated durable staging required")}
 order,schema,types,e:=relationalStageCatalog(ctx,conn);if e!=nil{return nil,e}
 return &relationalAStage{conn:conn,order:order,schema:schema,types:types},nil
}

func relationalStageCatalog(ctx context.Context,conn *pgx.Conn)([]string,map[string][]string,map[string][]uint32,error){
 schema:=sensorsor.CandidateControlColumns()
 order:=append(append([]string(nil),relationalCopyOrder...),sensorsor.CandidateControlCopyOrder...)
 for _,name:=range relationalCopyOrder{schema[name]=sensorsor.RelationalSchema[name]}
 // The four stream parents have one additional SQL-supplied constant
 // column, not a source-projector field. Check the entire physical roster.
 physical:=make(map[string][]string,len(schema))
 for name,cols:=range schema{physical[name]=append([]string(nil),cols...)}
 for _,name:=range []string{"sensor_observation","sensor_conntrack_event","sensor_identity_snapshot","sensor_health"}{physical[name]=append(physical[name],"stream")}
 types,e:=localCatalogTypesIn(ctx,conn,order,physical,true,true,"pathfinder_a_stage");if e!=nil{return nil,nil,nil,e}
 for name,cols:=range schema{types[name]=types[name][:len(cols)]}
 return order,schema,types,nil
}

// The live entry point has exactly one allocation authority.
func(a *relationalAStage)commit(ctx context.Context,dir,key string,sensor LiveSensor,maxRecords,maxBytes int)(localBulkCommitResult,error){
 return a.commitWithReservation(ctx,dir,key,sensor,maxRecords,maxBytes,reserveSlotLab)
}

// Resolve storage inside the original transaction. On replay, assert
// membership without allocating or returning a schema for COPY. Disposable
// tests use this body with a test-only reservation function.
type relationalAReservation func(context.Context,pgx.Tx,string,string,bool)(string,error)

func(a *relationalAStage)commitWithReservation(ctx context.Context,dir,key string,sensor LiveSensor,maxRecords,maxBytes int,reserve relationalAReservation)(result localBulkCommitResult,err error){
 if a==nil||a.conn==nil||ctx==nil||reserve==nil||maxRecords<1||maxRecords>liveProjectionRecords||maxBytes<1||maxBytes>liveProjectionSourceBytes{return result,errors.New("invalid A staging worker")}
 meta,err:=sensoringest.ReadReadyReceipt(dir,key);if err!=nil{return result,err}
 if err=validateRetainedObservationVersion(meta);err!=nil{return result,err}
 plan,err:=liveOriginalPlan(meta,key,sensor);if err!=nil{return result,err}
 proof,err:=sensoringest.VerificationProof(meta);if err!=nil{return result,err}
 pin:=strings.TrimSuffix(string(proof),"\n")
 base,err:=readbackBase(plan.Stream);if err!=nil{return result,err}
 tx,err:=a.conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.ReadCommitted});if err!=nil{return result,err}
 defer tx.Rollback(context.Background())
 if err=lockBulkOriginals(ctx,tx,[]sensorsor.BatchSQL{plan});err!=nil{return result,err}
 var prior string;var count int64
 err=tx.QueryRow(ctx,"SELECT receipt_proof,source_records FROM pathfinder_a_stage.batch_completion WHERE batch_id=$1::text::uuid",plan.BatchUUID).Scan(&prior,&count)
 if err==nil{
  if prior!=pin||count!=int64(meta.RecordCount){return result,errors.New("A staging replay conflict")}
  if _,err=reserve(ctx,tx,plan.BatchUUID,pin,true);err!=nil{return result,err}
  if err=tx.Commit(ctx);err!=nil{return result,err}
  result.ReplayedBatches=1;result.ReplayedRecords=count;return result,nil
 }
 if !errors.Is(err,pgx.ErrNoRows){return result,err}
 if meta.HasObservedRange(){
  plan.Evidence=sensorsor.NewRelationalNative()
  plan.Evidence.Count=meta.RecordCount;plan.Evidence.First=meta.FirstObservedAt;plan.Evidence.Last=meta.LastObservedAt
  if err=plan.Validate();err!=nil{return result,err}
 }else{plan,err=summarizeLiveOriginal(ctx,dir,key,sensor);if err!=nil{return result,err}}
 // Existing batch metadata is shared. An existing legacy batch without
 // this candidate's completion fails on the unique key, not reprojected.
 if err=registerBulkSegment(ctx,tx,plan);err!=nil{return result,err}
 if err=registerBulkBatches(ctx,tx,[]sensorsor.BatchSQL{plan});err!=nil{return result,err}
 sourceSchema,err:=reserve(ctx,tx,plan.BatchUUID,pin,false);if err!=nil{return result,err}
 result.CopyTables=make(map[string]localBulkTableMetrics)
 next:=1
 actual,err:=prepareLiveRelational(ctx,dir,key,sensor,false,maxRecords,maxBytes,func(chunk liveProjectionChunk)error{
  e:=chunk.Evidence
  if chunk.First!=next||e.Tables[base].RowCount()!=e.Count{return errors.New("A staging ordinal/parent mismatch")}
  for name,t:=range e.Tables{
   allowed:=localAllowedTable(base,name,true)
   if !allowed&&base=="sensor_observation"&&meta.SchemaVersion=="7"{for _,v:=range sensorsor.CandidateControlCopyOrder{if name==v{allowed=true;break}}}
   if !allowed||t==nil||t.Table!=name||t.NativeRows==nil||len(t.Rows)!=0||!reflect.DeepEqual(t.Names,a.schema[name]){return fmt.Errorf("A staging invalid projection %s",name)}
  }
  if err:=copyProjectionTablesInto(ctx,tx,e,&result,a.order,a.types,sourceSchema);err!=nil{return err}
  next+=e.Count;result.ProjectionWindows++;return nil
 })
 if err!=nil{return result,err}
 if !sameLiveOriginalSummary(plan,actual)||next!=meta.RecordCount+1||result.CopyTables[base].Rows!=int64(meta.RecordCount){return result,errors.New("A staging incomplete original")}
 if _,err=tx.Exec(ctx,"SET CONSTRAINTS ALL IMMEDIATE");err!=nil{return result,err}
 if _,err=tx.Exec(ctx,"INSERT INTO pathfinder_a_stage.batch_completion(batch_id,receipt_proof,source_records) VALUES ($1::text::uuid,$2,$3)",plan.BatchUUID,pin,meta.RecordCount);err!=nil{return result,err}
 began:=time.Now()
 if err=tx.Commit(ctx);err!=nil{return localBulkCommitResult{},fmt.Errorf("A staging commit uncertain: %w",err)}
 result.CommitTime=time.Since(began);result.NewBatches=1;result.NewRecords=int64(meta.RecordCount)
 return result,nil
}

// One check at the original boundary, never on every typed record.
func validateRetainedObservationVersion(r sensoringest.ReadyReceipt)error{
 if r.Stream==sensoringest.Observations&&r.SchemaVersion!="7"{return errors.New("retained observations require V7")}
 return nil
}
