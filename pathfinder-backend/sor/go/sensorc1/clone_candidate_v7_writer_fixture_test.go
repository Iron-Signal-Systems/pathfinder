package sensorc1

import(
 "bufio"
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "errors"
 "fmt"
 "io"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 v7 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv7"
 "github.com/jackc/pgx/v5"
)

// candidateV7Writer is deliberately separate from live admission. The
// caller must already own an authenticated original and its exact summary.
// No production caller, READY acknowledgement or B notification is added.
type candidateV7Writer struct{
 worker *LocalPGWriter
 types map[string][]uint32
 schema map[string][]string
 order []string
}

func prepareCandidateV7Writer(ctx context.Context,w *LocalPGWriter)(*candidateV7Writer,error){
 if ctx==nil||w==nil||w.conn==nil||!w.relational{return nil,errors.New("V7 candidate: relational clone worker required")}
 // The existing connection preflight is still required; this adds
 // candidate-only table permissions and exact column roster checks.
 var db string
 if err:=w.conn.QueryRow(ctx,"SELECT current_database()").Scan(&db);err!=nil{return nil,err}
 if db!=CloneDatabase{return nil,errors.New("V7 candidate: isolated clone required")}
 schema:=sensorsor.CandidateControlColumns()
 order:=append([]string(nil),sensorsor.CandidateControlCopyOrder...)
 if err:=localCatalogPrivileges(ctx,w.conn,order,true);err!=nil{return nil,err}
 types,err:=localCatalogTypesFor(ctx,w.conn,order,schema,true,true);if err!=nil{return nil,err}
 for _,name:=range relationalCopyOrder{
  schema[name]=sensorsor.RelationalSchema[name];types[name]=w.types[name]
 }
 order=append(append([]string(nil),relationalCopyOrder...),order...)
 return &candidateV7Writer{worker:w,types:types,schema:schema,order:order},nil
}

func(w *candidateV7Writer)validateWindow(e *sensorsor.Evidence)error{
 if e==nil||!e.IsRelational()||e.Count<1||e.Tables["sensor_observation"].RowCount()!=e.Count{return errors.New("V7 candidate: incomplete base projection")}
 for name,t:=range e.Tables{
  cols:=w.schema[name]
  if name!="sensor_observation"&&name!="sensor_dns_question"&&name!="sensor_dns_record"&&name!="sensor_enrichment_name" {
   allowed:=false;for _,n:=range sensorsor.CandidateControlCopyOrder{if n==name{allowed=true;break}}
   if !allowed{return fmt.Errorf("V7 candidate: unexpected table %s",name)}
  }
  if t==nil||t.Table!=name||len(cols)==0||len(cols)!=len(t.Names)||len(cols)!=len(w.types[name])||t.NativeRows==nil||len(t.Rows)!=0{return fmt.Errorf("V7 candidate: bad table %s",name)}
  for i,c:=range cols{if t.Names[i]!=c{return fmt.Errorf("V7 candidate: column order %s",name)}}
 }
 return nil
}

// projectCandidateOriginal proves the exact original byte count, SHA256,
// record count, LF framing and timestamp range. Every emitted window is
// provisional; a late failure must roll back the whole transaction.
func projectCandidateOriginal(ctx context.Context,input io.Reader,plan sensorsor.BatchSQL,expectedSensor string,maxRecords,maxBytes int,emit func(*sensorsor.Evidence)error)error{
 return projectCandidateOriginalMode(ctx,input,plan,expectedSensor,maxRecords,maxBytes,false,emit)
}

// Share only source framing/digest/window mechanics with B. The typed
// decoder is explicitly selected for each independent original read.
func projectCandidateOriginalMode(ctx context.Context,input io.Reader,plan sensorsor.BatchSQL,expectedSensor string,maxRecords,maxBytes int,independent bool,emit func(*sensorsor.Evidence)error)error{
 if ctx==nil||input==nil||emit==nil||plan.Evidence==nil||!safeID.MatchString(expectedSensor)||maxRecords<1||maxRecords>liveProjectionRecords||maxBytes<1||maxBytes>liveProjectionSourceBytes{return errors.New("V7 candidate: invalid projection limits")}
 h:=sha256.New()
 limited:=&io.LimitedReader{R:input,N:int64(plan.Bytes)}
 scan:=bufio.NewScanner(io.TeeReader(limited,h))
 scan.Buffer(make([]byte,64<<10),v7.MaxRecordBytes+2)
 scan.Split(func(data []byte,eof bool)(int,[]byte,error){
  if i:=bytes.IndexByte(data,'\n');i>=0{return i+1,data[:i],nil}
  if eof&&len(data)>0{return 0,nil,errors.New("V7 candidate: missing LF")}
  return 0,nil,nil
 })
 var validator v7.Validator
 e:=sensorsor.NewRelationalNative()
 total,size,windowBytes:=0,0,0
 var first,last time.Time
 flush:=func()error{
  if e.Count==0{return nil}
  if first.IsZero()||e.First.Before(first){first=e.First}
  if last.IsZero()||e.Last.After(last){last=e.Last}
  if err:=emit(e);err!=nil{return err}
  e=sensorsor.NewRelationalNative();windowBytes=0
  return nil
 }
 for scan.Scan(){
  if err:=ctx.Err();err!=nil{return err}
  raw:=scan.Bytes();need:=len(raw)+1
  if len(raw)==0||len(raw)>v7.MaxRecordBytes||need>maxBytes||bytes.IndexByte(raw,'\r')>=0||total>=plan.Evidence.Count{return errors.New("V7 candidate: invalid original framing or limits")}
  if e.Count>=maxRecords||need>maxBytes-windowBytes{if err:=flush();err!=nil{return err}}
  pc:=sensorsor.Context{SensorUUID:plan.SensorUUID,BatchUUID:plan.BatchUUID,StartOrdinal:total-e.Count+1}
  // Expected source identity is supplied separately by the registered
  // sensor caller through the wrapper below, never inferred from UUID.
  var err error
  if independent{err=e.AppendVerifiedV7Candidate(pc,int64(total+1),raw,expectedSensor)}else{err=e.AppendV7Candidate(pc,int64(total+1),raw,expectedSensor,&validator)}
  if err!=nil{return err}
  total++;size+=need;windowBytes+=need
 }
 if err:=scan.Err();err!=nil{return err}
 if limited.N!=0||size!=plan.Bytes||total!=plan.Evidence.Count||hex.EncodeToString(h.Sum(nil))!=plan.SHA{return errors.New("V7 candidate: source digest/count/size differs")}
 var extra [1]byte
 if n,err:=io.ReadFull(input,extra[:]);n!=0||err!=io.EOF{return errors.New("V7 candidate: trailing source bytes")}
 if err:=flush();err!=nil{return err}
 if !first.Equal(plan.Evidence.First)||!last.Equal(plan.Evidence.Last){return errors.New("V7 candidate: observed range differs")}
 return ctx.Err()
}

// Candidate entry point is not called by live service or receiver.
// The SQL schema-7 constraint must be separately authorized before this
// can commit. No receiver receipt or B acceptance is produced here.
func(w *candidateV7Writer)commitOriginal(ctx context.Context,input io.Reader,plan sensorsor.BatchSQL,sensor LiveSensor,maxRecords,maxBytes int)(result localBulkCommitResult,err error){
 if w==nil||w.worker==nil||ctx==nil||plan.Stream!="observations"||plan.SchemaVersion!="7"||sensor.SensorUUID!=plan.SensorUUID||!safeID.MatchString(sensor.SensorID)||!uuidPattern.MatchString(sensor.SensorUUID)||plan.Evidence==nil||!plan.Evidence.IsRelational()||len(plan.Evidence.Tables)!=0{return result,errors.New("V7 candidate: invalid original plan")}
 // Reuse common batch metadata limits without widening live admission.
 check:=plan;check.SchemaVersion="6";if err=check.Validate();err!=nil{return result,err}
 tx,err:=w.worker.conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.ReadCommitted});if err!=nil{return result,err}
 defer tx.Rollback(context.Background())
 plans:=[]sensorsor.BatchSQL{plan}
 if err=lockBulkOriginals(ctx,tx,plans);err!=nil{return result,err}
 states,segment,err:=inspectBulkOriginals(ctx,tx,plans);if err!=nil{return result,err}
 if states[0]!=SQLNew{return result,fmt.Errorf("V7 candidate: refuses non-new original %s",states[0])}
 if !segment{if err=registerBulkSegment(ctx,tx,plan);err!=nil{return result,err}}
 if err=registerBulkBatches(ctx,tx,plans);err!=nil{return result,err}
 result.CopyTables=make(map[string]localBulkTableMetrics)
 err=projectCandidateOriginal(ctx,input,plan,sensor.SensorID,maxRecords,maxBytes,func(e *sensorsor.Evidence)error{
  if err:=w.validateWindow(e);err!=nil{return err}
  result.ProjectionWindows++
  return copyProjectionTables(ctx,tx,e,&result,w.order,w.types)
 })
 if err!=nil{return result,err}
 if result.CopyTables["sensor_observation"].Rows!=int64(plan.Evidence.Count){return result,errors.New("V7 candidate: base COPY count mismatch")}
 // Deferred DHCP relay FK checked before completion. The candidate
 // completion does not notify the running V6-only verifier.
 if _,err=tx.Exec(ctx,"SET CONSTRAINTS ALL IMMEDIATE");err!=nil{return result,err}
 tag,err:=tx.Exec(ctx,"INSERT INTO pathfinder.sensor_batch_index_completion(batch_id,indexed_record_count,indexer_version) VALUES ($1::text::uuid,$2,'sensorsor-copy-v7-candidate')",plan.BatchUUID,plan.Evidence.Count)
 if err!=nil{return result,err};if tag.RowsAffected()!=1{return result,errors.New("V7 candidate: completion count mismatch")}
 if err=tx.Commit(ctx);err!=nil{return localBulkCommitResult{},fmt.Errorf("V7 candidate: commit uncertain: %w",err)}
 result.NewBatches=1;result.NewRecords=int64(plan.Evidence.Count)
 return result,nil
}
