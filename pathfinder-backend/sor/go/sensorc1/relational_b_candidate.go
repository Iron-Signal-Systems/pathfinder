package sensorc1

import(
 "context"
 "errors"
 "fmt"
 "reflect"
 "strings"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "github.com/jackc/pgx/v5"
 "github.com/jackc/pgx/v5/pgtype"
)

// Isolated wired B. No A worker, A projection cache, or legacy proof
// publisher. A and B own separate connections and roles. Stable catalog
// checks are once per worker; DDL/privilege changes require stopped workers.
type relationalBStage struct{
 conn *pgx.Conn
 schema map[string][]string
 types map[string][]uint32
}
func prepareRelationalBStage(ctx context.Context,conn *pgx.Conn)(*relationalBStage,error){
 if ctx==nil||conn==nil{return nil,errors.New("missing B staging connection")}
 var role string;var safe bool
 if e:=conn.QueryRow(ctx,`SELECT current_user,current_database()='pathfinder_c1_clone'
 AND current_setting('default_transaction_read_only')='on'
 AND NOT (SELECT rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls FROM pg_roles WHERE rolname=current_user)
 AND NOT has_schema_privilege(current_user,'pathfinder','CREATE')
 AND NOT has_schema_privilege(current_user,'pathfinder_a_stage','CREATE')
 AND NOT has_schema_privilege(current_user,'pathfinder_c_retained','CREATE')
 AND NOT EXISTS(SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
 WHERE n.nspname IN ('pathfinder','pathfinder_a_stage','pathfinder_correlation','pathfinder_c_retained') AND c.relkind IN ('r','p','v','m','f')
 AND (has_table_privilege(current_user,c.oid,'INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER')
 OR has_any_column_privilege(current_user,c.oid,'INSERT,UPDATE,REFERENCES')))`).Scan(&role,&safe);e!=nil{return nil,e}
 if !safe{return nil,errors.New("B staging requires independent read-only authority")}
 order,schema,types,e:=relationalStageCatalog(ctx,conn);if e!=nil{return nil,e}
 tables:=append(append([]string(nil),order...),"batch_completion","sensor_wifi_observation","sensor_wifi_suite","sensor_wifi_ie","sensor_bt_classic_observation","sensor_bt_classic_service","sensor_bt_classic_eir","sensor_ble_observation","sensor_ble_service","sensor_ble_ad","sensor_ble_manufacturer")
 var all bool
 if e=conn.QueryRow(ctx,`SELECT bool_and(has_table_privilege(current_user,'pathfinder_a_stage.'||n,'SELECT'))
 FROM unnest($1::text[]) n`,tables).Scan(&all);e!=nil{return nil,e}
 if !all{return nil,errors.New("B staging SELECT denied")}
 return &relationalBStage{conn:conn,schema:schema,types:types},nil
}

// Check exact original metadata from B's independent source traversal,
// not A's summary. This includes the segment and immutable READY pin.
func verifyStageMetadata(ctx context.Context,tx pgx.Tx,p sensorsor.BatchSQL,pin string)error{
 var ok bool
 e:=tx.QueryRow(ctx,`SELECT EXISTS(SELECT 1 FROM pathfinder.sensor_batch b
 JOIN pathfinder.sensor_segment s ON s.segment_id=b.segment_id
 JOIN pathfinder_a_stage.batch_completion c ON c.batch_id=b.batch_id
 WHERE b.batch_id=$1::text::uuid AND b.sensor_id=$2::text::uuid AND b.stream=$3 AND b.wire_batch_id=$4
 AND b.schema_version=$5 AND b.payload_sha256=$6 AND b.payload_bytes=$7 AND b.record_count=$8
 AND b.preserved_at=$9 AND b.first_observed_at=$10 AND b.last_observed_at=$11 AND b.custody_reference=$12
 AND s.segment_id=$13::text::uuid AND s.sensor_id=b.sensor_id AND s.stream=b.stream
 AND s.source_filename=$14 AND s.stored_sha256=$6 AND s.stored_bytes=$7 AND s.record_count=$8
 AND s.custody_reference=$15 AND c.receipt_proof=$16 AND c.source_records=$8)`,
 p.BatchUUID,p.SensorUUID,p.Stream,p.WireBatchID,p.SchemaVersion,p.SHA,int64(p.Bytes),int64(p.Evidence.Count),
 localPGTime(p.PreservedAt),localPGTime(p.Evidence.First),localPGTime(p.Evidence.Last),p.Reference,
 p.SegmentUUID,p.SegmentFilename,p.SegmentReference,pin).Scan(&ok)
 if e!=nil{return e};if !ok{return errors.New("B staging original metadata mismatch")};return nil
}

func(v *relationalBStage)verifyInSlot(ctx context.Context,dir,key string,sensor LiveSensor,maxRecords,maxBytes,slot int,generation int64)(sensoringest.ReadyReceipt,error){
 schema,e:=slotLabSchema(slot,generation);if e!=nil{return sensoringest.ReadyReceipt{},e}
 return v.verifyFrom(ctx,dir,key,sensor,maxRecords,maxBytes,schema,slot,generation)
}

// Readback mechanics serve native snapshots and disposable SQL regressions.
// The native entry point validates the exact slot identifier first.
func(v *relationalBStage)verifyFrom(ctx context.Context,dir,key string,sensor LiveSensor,maxRecords,maxBytes int,sourceSchema string,slot int,generation int64)(sensoringest.ReadyReceipt,error){
 var zero sensoringest.ReadyReceipt
 if v==nil||v.conn==nil||ctx==nil||maxRecords<1||maxRecords>liveProjectionRecords||maxBytes<1||maxBytes>liveProjectionSourceBytes{return zero,errors.New("invalid B staging worker")}
 meta,e:=sensoringest.ReadReadyReceipt(dir,key);if e!=nil{return zero,e}
 if e=validateRetainedObservationVersion(meta);e!=nil{return zero,e}
 plan,e:=liveOriginalPlan(meta,key,sensor);if e!=nil{return zero,e}
 proof,e:=sensoringest.VerificationProof(meta);if e!=nil{return zero,e}
 pin:=strings.TrimSuffix(string(proof),"\n")
 base,e:=readbackBase(plan.Stream);if e!=nil{return zero,e}
 names:=localFamilyTables(base,true)
 // Verify the complete V7 child roster, including absent children.
 if base=="sensor_observation"{names=append(names,sensorsor.CandidateControlCopyOrder...)}
 if slot!=0{
  // Acquire the session lease BEFORE taking the repeatable-read
  // snapshot. TRUNCATE is not MVCC-safe across an old snapshot.
  if _,e=v.conn.Exec(ctx,"SELECT pg_advisory_lock_shared(731942,$1)",slot);e!=nil{return zero,e}
  defer releaseSlotLabLease(v.conn,slot)
 }
 tx,e:=v.conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.RepeatableRead,AccessMode:pgx.ReadOnly});if e!=nil{return zero,e}
 defer tx.Rollback(context.Background())
 var complete bool
 if e=tx.QueryRow(ctx,"SELECT EXISTS(SELECT 1 FROM pathfinder_a_stage.batch_completion WHERE batch_id=$1::text::uuid AND receipt_proof=$2 AND source_records=$3)",plan.BatchUUID,pin,meta.RecordCount).Scan(&complete);e!=nil{return zero,e}
 if !complete{return zero,errLiveOriginalNotCommitted}
 if slot!=0{if e=checkSlotLabMember(ctx,tx,plan.BatchUUID,pin,slot,generation);e!=nil{return zero,e}}
 queries:=make(map[string]string,len(names));cursors:=make(map[string]string,len(names))
 for _,name:=range names{
  var q string;var x error
  if base=="sensor_observation"{q,x=candidateBQuery(name,v.schema[name])}else{q,x=localBQuery(name,true)}
  if x!=nil{return zero,x}
  if strings.Count(q,"$1::text::uuid")!=1||!uuidPattern.MatchString(plan.BatchUUID){return zero,errors.New("invalid B stage query")}
  q=strings.ReplaceAll(q,"pathfinder.",sourceSchema+".")
  queries[name]=strings.Replace(q,"$1::text::uuid",sensorsor.Quote(plan.BatchUUID)+"::uuid",1)
 }
 next:=1
 actual,e:=prepareLiveRelational(ctx,dir,key,sensor,true,maxRecords,maxBytes,func(chunk liveProjectionChunk)error{
  p:=chunk.Evidence
  if chunk.First!=next||!p.IsNative()||!p.IsRelational()||p.Tables[base].RowCount()!=p.Count{return errors.New("B staging projection continuity")}
  for name,t:=range p.Tables{
   if _,ok:=queries[name];!ok||t==nil||t.Table!=name||t.NativeRows==nil||len(t.Rows)!=0||!reflect.DeepEqual(t.Names,v.schema[name]){return fmt.Errorf("B staging unexpected projection %s",name)}
  }
  for _,name:=range names{
   table:=p.Tables[name];n:=table.RowCount();if n==0{continue}
   cursor:=cursors[name]
   if cursor==""{
    cursor="pf_stage_b_"+name
    if len(cursor)>63{return errors.New("B stage cursor name too long")}
    if _,x:=tx.Exec(ctx,"DECLARE "+cursor+" NO SCROLL CURSOR FOR "+queries[name]);x!=nil{return x}
    cursors[name]=cursor
   }
   rows,x:=tx.Query(ctx,fmt.Sprintf("FETCH FORWARD %d FROM %s",n,cursor),pgx.QueryResultFormats{pgtype.BinaryFormatCode});if x!=nil{return x}
   x=compareLocalTableRowsWithContract(v.conn,true,rows,table,name,n,v.types[name],v.schema[name]);rows.Close();if x!=nil{return x}
  }
  next+=p.Count;return nil
 })
 if e!=nil{return zero,e}
 summary:=actual;summary.Evidence=nil
 if summary!=plan||next!=meta.RecordCount+1{return zero,errors.New("B staging original changed")}
 if e=verifyStageMetadata(ctx,tx,actual,pin);e!=nil{return zero,e}
 for _,name:=range names{
  // No cursor creation for entirely absent families. Still probe exact
  // batch membership and binary contract; extras are always rejected.
  q:=queries[name]+" LIMIT 1"
  if cursor:=cursors[name];cursor!=""{q="FETCH FORWARD 1 FROM "+cursor}
  rows,x:=tx.Query(ctx,q,pgx.QueryResultFormats{pgtype.BinaryFormatCode});if x!=nil{return zero,x}
  x=compareLocalTableRowsWithContract(v.conn,true,rows,nil,name,0,v.types[name],v.schema[name]);rows.Close();if x!=nil{return zero,x}
 }
 if e=tx.Commit(ctx);e!=nil{return zero,e}
 return meta,nil
}
