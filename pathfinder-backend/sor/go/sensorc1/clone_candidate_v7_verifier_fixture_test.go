package sensorc1

import (
 "context"
 "errors"
 "fmt"
 "io"
 "reflect"
 "strings"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "github.com/jackc/pgx/v5"
 "github.com/jackc/pgx/v5/pgtype"
)

// Predecessor V7 verifier fixture. The retained relational B stage uses
// the shared query and binary comparison helpers, not this transaction.
// A separate candidate verifier uses the existing read-only worker and
// an independent read of the original. It cannot publish a custody proof.
type candidateV7Verifier struct{
 worker *LocalPGVerifier
 types map[string][]uint32
 schema map[string][]string
 order []string
}
func prepareCandidateV7Verifier(ctx context.Context,v *LocalPGVerifier)(*candidateV7Verifier,error){
 if ctx==nil||v==nil||v.conn==nil||!v.relational{return nil,errors.New("V7 B: relational read-only clone required")}
 // Re-run the existing schema-wide privilege guard, not just SELECT on
 // new tables. B must have no evidence mutation privileges anywhere.
 baseTypes,err:=localCatalogTypes(ctx,v.conn,true);if err!=nil{return nil,err}
 // Socket/session guard is enforced by OpenLocalPGVerifier before any live worker is admitted.
 var safe bool
 if err=v.conn.QueryRow(ctx,`SELECT current_database()='pathfinder_c1_clone' AND current_user=$1 AND current_setting('default_transaction_read_only')='on' AND NOT EXISTS(SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='pathfinder' AND c.relkind IN ('r','p','v','m','f') AND (has_table_privilege(current_user,c.oid,'INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER') OR has_any_column_privilege(current_user,c.oid,'INSERT,UPDATE,REFERENCES')))`,v.role).Scan(&safe);err!=nil{return nil,err};if !safe{return nil,errors.New("V7 B: unsafe verifier privileges")}
 if !reflect.DeepEqual(baseTypes,v.types){return nil,errors.New("V7 B: base catalog drift")}
 schema:=sensorsor.CandidateControlColumns()
 order:=append([]string(nil),sensorsor.CandidateControlCopyOrder...)
 if err=localCatalogPrivileges(ctx,v.conn,order,false);err!=nil{return nil,err}
 types,err:=localCatalogTypesFor(ctx,v.conn,order,schema,true,true);if err!=nil{return nil,err}
 names:=localFamilyTables("sensor_observation",true)
 for _,name:=range names{schema[name]=sensorsor.RelationalSchema[name];types[name]=baseTypes[name]}
 return &candidateV7Verifier{worker:v,types:types,schema:schema,order:append(names,order...)},nil
}

func(v *candidateV7Verifier)verifyOriginal(ctx context.Context,input io.Reader,plan sensorsor.BatchSQL,sensor LiveSensor,maxRecords,maxBytes int)error{
 if v==nil||v.worker==nil||ctx==nil||input==nil||plan.Stream!="observations"||plan.SchemaVersion!="7"||sensor.SensorUUID!=plan.SensorUUID||!safeID.MatchString(sensor.SensorID)||!uuidPattern.MatchString(sensor.SensorUUID)||plan.Evidence==nil||!plan.Evidence.IsRelational()||len(plan.Evidence.Tables)!=0{return errors.New("V7 B: invalid original plan")}
 check:=plan;check.SchemaVersion="6";if err:=check.Validate();err!=nil{return err}
 tx,err:=v.worker.conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.RepeatableRead,AccessMode:pgx.ReadOnly});if err!=nil{return err}
 defer tx.Rollback(context.Background())
 var state string
 if err=tx.QueryRow(ctx,pgInspectQuery(plan)).Scan(&state);err!=nil{return err}
 if SQLBatchState(state)==SQLNew{return errLiveOriginalNotCommitted}
 if SQLBatchState(state)!=SQLComplete{return fmt.Errorf("V7 B: refuses %s original",state)}
 cursors:=make(map[string]string,len(v.order))
 for _,name:=range v.order{
  q,e:=candidateBQuery(name,v.schema[name]);if e!=nil{return e}
  if strings.Count(q,"$1::text::uuid")!=1||!uuidPattern.MatchString(plan.BatchUUID){return errors.New("V7 B: invalid cursor identity")}
  q=strings.Replace(q,"$1::text::uuid",sensorsor.Quote(plan.BatchUUID)+"::uuid",1)
  cursor:="pf_v7_"+name
  if len(cursor)>63{return errors.New("V7 B: cursor name too long")}
  if _,e=tx.Exec(ctx,"DECLARE "+cursor+" NO SCROLL CURSOR FOR "+q);e!=nil{return e}
  cursors[name]=cursor
 }
 err=projectCandidateOriginalMode(ctx,input,plan,sensor.SensorID,maxRecords,maxBytes,true,func(e *sensorsor.Evidence)error{
  if e.Tables["sensor_observation"].RowCount()!=e.Count{return errors.New("V7 B: incomplete source parent")}
  for name,t:=range e.Tables{
   if _,ok:=cursors[name];!ok||t==nil||t.Table!=name||!reflect.DeepEqual(t.Names,v.schema[name])||t.NativeRows==nil||len(t.Rows)!=0{return fmt.Errorf("V7 B: invalid projected table %s",name)}
  }
  for _,name:=range v.order{
   table:=e.Tables[name];n:=table.RowCount();if n==0{continue}
   rows,err:=tx.Query(ctx,fmt.Sprintf("FETCH FORWARD %d FROM %s",n,cursors[name]),pgx.QueryResultFormats{pgtype.BinaryFormatCode});if err!=nil{return err}
   err=v.worker.compareTableRowsWithContract(rows,table,name,n,v.types[name],v.schema[name]);rows.Close();if err!=nil{return err}
  }
  return nil
 })
 if err!=nil{return err}
 // Probe every cursor once, even a table absent from every source record.
 for _,name:=range v.order{
  rows,e:=tx.Query(ctx,"FETCH FORWARD 1 FROM "+cursors[name],pgx.QueryResultFormats{pgtype.BinaryFormatCode});if e!=nil{return e}
  e=v.worker.compareTableRowsWithContract(rows,nil,name,0,v.types[name],v.schema[name]);rows.Close();if e!=nil{return e}
 }
 return tx.Commit(ctx)
}

