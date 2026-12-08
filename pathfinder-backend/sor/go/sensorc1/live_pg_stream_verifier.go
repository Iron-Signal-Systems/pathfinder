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

// A missing completion is ordinary scheduling deferral, never acceptance.
var errLiveMixedPending=errors.New("C1 live B: mixed batch committed during discovery")
var errLiveOriginalNotCommitted=errors.New("C1 live B: original not committed in snapshot")

// The B worker opens one read-only snapshot and one ordered cursor per
// evidence table. Each cursor advances only forward: no OFFSET paging,
// repeated full-batch scans, or ingest-side projection dependency.
// Final one-row probes cover even tables expected to be entirely empty.
func(v *LocalPGVerifier) verifyLiveRelational(ctx context.Context,directory,key string,sensor LiveSensor,maxRecords,maxBytes int,mixed ...mixedBatchPin)error{
 if v==nil||v.conn==nil||!v.relational||ctx==nil||maxRecords<1||maxRecords>liveProjectionRecords||maxBytes<1||maxBytes>liveProjectionSourceBytes{return errors.New("C1 live B: invalid streaming verifier")}
 meta,err:=sensoringest.ReadReadyReceipt(directory,key);if err!=nil{return err}
 initial,err:=liveOriginalPlan(meta,key,sensor);if err!=nil{return err}
 var radio *wirelessSQLContract
 var base string
 var names []string
 if sensoringest.IsWireless(meta.Stream){
  radio,err=prepareWirelessSQL(ctx,v.conn,initial.Stream,false);if err!=nil{return err};base=radio.table;names=[]string{base}
 }else{
  base,err=readbackBase(initial.Stream);if err!=nil{return err};names=localFamilyTables(base,true)
 }
 var v7verifier *candidateV7Verifier
 if initial.SchemaVersion=="7"{v7verifier,err=prepareCandidateV7Verifier(ctx,v);if err!=nil{return err};names=v7verifier.order}
 compareRows:=func(rows pgx.Rows,table *sensorsor.Columns,name string,count int)error{
  if radio!=nil{return v.compareTableRowsWithContract(rows,table,name,count,radio.types[name],radio.schema[name])}
  if v7verifier!=nil{return v.compareTableRowsWithContract(rows,table,name,count,v7verifier.types[name],v7verifier.schema[name])}
  return v.compareTableRows(rows,table,name,count)
 }
 tx,err:=v.conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.RepeatableRead,AccessMode:pgx.ReadOnly});if err!=nil{return err}
 defer tx.Rollback(context.Background())
 // Establish visibility inside the same snapshot, before reading any
 // evidence. This is also the sole relational live scheduling check.
 var complete bool
 if err=tx.QueryRow(ctx,"SELECT EXISTS(SELECT 1 FROM pathfinder.sensor_batch_index_completion WHERE batch_id=$1::text::uuid)",initial.BatchUUID).Scan(&complete);err!=nil{return err}
 if !complete{return errLiveOriginalNotCommitted}
 if len(mixed)>1{return errors.New("C1 live B: multiple mixed pins")}
 if len(mixed)==1{
  actual,ok,e:=readMixedPin(ctx,tx,initial.BatchUUID);if e!=nil{return e}
  if mixed[0].Floor.IsZero(){
   if ok{return errLiveMixedPending}
   mixed=nil
  }else if !ok||actual!=mixed[0]{return errors.New("C1 live B: mixed metadata changed")}
 }
 cursors:=make(map[string]string,len(names))
 for _,name:=range names{
  var q string;var e error
  if radio!=nil{q=radio.query()}else if v7verifier!=nil{q,e=candidateBQuery(name,v7verifier.schema[name])}else{q,e=localBQuery(name,true)};if e!=nil{return e}
  // The query is a fixed catalog-generated statement. Only the validated
  // deterministic UUID is substituted; cursor names are fixed catalog names.
  // A persistent pgx connection caches FETCH descriptions by SQL text.
  // Bind each cursor name to its table, never to a family-relative ordinal:
  // otherwise a health FETCH can reuse an observation result description.
  if strings.Count(q,"$1::text::uuid")!=1||!uuidPattern.MatchString(initial.BatchUUID){return errors.New("C1 live B: invalid cursor query")}
  q=strings.Replace(q,"$1::text::uuid",sensorsor.Quote(initial.BatchUUID)+"::uuid",1)
  cursor:="pf_verify_"+name
  if _,e=tx.Exec(ctx,"DECLARE "+cursor+" NO SCROLL CURSOR FOR "+q);e!=nil{return e}
  cursors[name]=cursor
 }
 next,total:=1,0
 compare:=func(chunk liveProjectionChunk)error{
  if (len(mixed)==0&&chunk.First!=next)||(len(mixed)==1&&chunk.First<next)||!chunk.Evidence.IsRelational()||!chunk.Evidence.IsNative(){return errors.New("C1 live B: invalid projection continuity")}
  if parent:=chunk.Evidence.Tables[base];parent==nil||parent.RowCount()!=chunk.Evidence.Count{return errors.New("C1 live B: missing parent projection")}
  for name,table:=range chunk.Evidence.Tables{
   valid:=table!=nil&&localAllowedTable(base,name,true)&&localSameSchema(table,name,true)
   if radio!=nil{valid=table!=nil&&name==radio.table&&reflect.DeepEqual(table.Names,radio.schema[name])}
   if v7verifier!=nil{_,exists:=cursors[name];valid=table!=nil&&exists&&reflect.DeepEqual(table.Names,v7verifier.schema[name])}
   if !valid||table.NativeRows==nil||len(table.Rows)!=0{return fmt.Errorf("C1 live B: invalid projected table %s",name)}
  }
  for _,name:=range names{
   table:=chunk.Evidence.Tables[name]
   count:=table.RowCount()
   if count==0{continue}
   // FETCH streams rows through pgx, not an application-side result
   // materialization. The requested count is the exact projected count.
   rows,e:=tx.Query(ctx,fmt.Sprintf("FETCH FORWARD %d FROM %s",count,cursors[name]),pgx.QueryResultFormats{pgtype.BinaryFormatCode})
   if e!=nil{return e}
   e=compareRows(rows,table,name,count)
   rows.Close()
   if e!=nil{return e}
  }
  next=chunk.First+chunk.Evidence.Count;total+=chunk.Evidence.Count
  return nil
 }
 var actual sensorsor.BatchSQL
 if len(mixed)==1{
  selection,e:=projectMixed(ctx,directory,key,sensor,meta,mixed[0].Floor,true,maxRecords,maxBytes,compare);if e!=nil{return e}
  if !mixed[0].matches(selection){return errors.New("C1 live B: mixed selection differs from committed metadata")}
  actual,err=mixedPlan(meta,key,sensor,selection)
 }else{actual,err=prepareLiveRelational(ctx,directory,key,sensor,true,maxRecords,maxBytes,compare)}
 if err!=nil{return err}
 if total!=actual.Evidence.Count{return errors.New("C1 live B: incomplete source projection")}
 // The source reader verifies the original digest, record count and size
 // before returning. Reconcile all immutable identity and time metadata
 // against the snapshot; never substitute A's summary for independent B.
 summary:=actual;summary.Evidence=nil
 if summary!=initial{return errors.New("C1 live B: READY metadata changed")}
 var state string
 if err=tx.QueryRow(ctx,pgInspectQuery(actual)).Scan(&state);err!=nil{return err}
 if SQLBatchState(state)!=SQLComplete{return fmt.Errorf("C1 live B: refuse %s original",state)}
 for _,name:=range names{
  rows,e:=tx.Query(ctx,"FETCH FORWARD 1 FROM "+cursors[name],pgx.QueryResultFormats{pgtype.BinaryFormatCode})
  if e!=nil{return e}
  // Check the SQL field contract even on a zero-row table and fail on
  // any extra evidence (including trailing children or unexpected tables).
  e=compareRows(rows,nil,name,0)
  rows.Close()
  if e!=nil{return e}
 }
 return tx.Commit(ctx)
}
