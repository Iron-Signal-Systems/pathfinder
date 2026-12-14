package sensorc1

import(
 "context"
 "encoding/json"
 "errors"
 "fmt"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 ws "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/wirelesssor"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
 "github.com/jackc/pgx/v5"
)

// Isolated whole-original candidate. Not reachable from live dispatch.
// A uses the existing natural identity locks, segment registration,
// metadata inspection and completion transaction. B independently opens
// READY and reconstructs exact typed SQL evidence in a read-only snapshot.
// Uses the shared stream floor; never use a live DB.
func wirelessOriginalPlan[T w.Facts](directory,key string,sensor LiveSensor)(sensoringest.ReadyReceipt,sensorsor.BatchSQL,error){
 m,e:=sensoringest.ReadReadyReceipt(directory,key);if e!=nil{return m,sensorsor.BatchSQL{},e}
 if !safeID.MatchString(sensor.SensorID)||!uuidPattern.MatchString(sensor.SensorUUID)||
 m.SensorID!=sensor.SensorID||!bulk.IsWirelessStream(string(m.Stream))||string(m.Stream)!=w.Stream[T]()||
 m.SchemaVersion!="1"||!localDigest(m.SHA256)||!m.HasObservedRange()||m.LastObservedAt.Before(m.FirstObservedAt){
  return m,sensorsor.BatchSQL{},errors.New("C1 wireless: invalid original identity or bounds")
 }
 plan:=sensorsor.BatchSQL{
  SensorUUID:sensor.SensorUUID,SegmentUUID:sensorsor.ID("receiver-live-segment-v1",sensor.SensorUUID,string(m.Stream),m.SHA256),
  BatchUUID:sensorsor.ID("receiver-live-batch-v1",sensor.SensorUUID,string(m.Stream),m.BatchID),
  Stream:string(m.Stream),WireBatchID:m.BatchID,SchemaVersion:"1",SegmentFilename:m.SHA256+".ndjson",SegmentSHA:m.SHA256,
  SegmentReference:"receiver-payload-sha256:"+m.SHA256,SegmentBytes:int64(m.PayloadBytes),SegmentRecords:int64(m.RecordCount),
  SHA:m.SHA256,Reference:receiverBatchReference(key),Bytes:m.PayloadBytes,PreservedAt:m.PreservedAt,Evidence:sensorsor.NewRelationalNative(),
 }
 plan.Evidence.Count=m.RecordCount;plan.Evidence.First=m.FirstObservedAt;plan.Evidence.Last=m.LastObservedAt
 return m,plan,nil
}

type wirelessOriginalBounds struct{n int;first,last int64}
func(s *wirelessOriginalBounds)add(raw []byte)error{
 // Header only: full typed decoding is done separately by A or B.
 // No completion can be derived from this header alone.
 var h struct{First *int64 `json:"first_ns"`;Last *int64 `json:"last_ns"`}
 if e:=json.Unmarshal(raw,&h);e!=nil||h.First==nil||h.Last==nil||*h.Last<*h.First{return errors.New("C1 wireless: invalid source bounds")}
 if s.n==0||*h.First<s.first{s.first=*h.First}
 if s.n==0||*h.Last>s.last{s.last=*h.Last}
 s.n++;return nil
}
func(s wirelessOriginalBounds)matches(m sensoringest.ReadyReceipt)bool{
 return s.n==m.RecordCount&&time.Unix(0,s.first).Equal(m.FirstObservedAt)&&time.Unix(0,s.last).Equal(m.LastObservedAt)
}
func wirelessCandidateDB(ctx context.Context,tx pgx.Tx,writer bool)error{
 var db,role string
 if e:=tx.QueryRow(ctx,"SELECT current_database(),current_user").Scan(&db,&role);e!=nil{return e}
 if db!="pathfinder_c1_clone"{return errors.New("C1 wireless: authorized database required")}
 if writer&&role!="postgres"{var allowed bool;if e:=tx.QueryRow(ctx,"SELECT has_function_privilege(current_user,'pathfinder.lock_wireless_retention_range(text,bigint,bigint)','EXECUTE')").Scan(&allowed);e!=nil{return e};if !allowed{return errors.New("C1 wireless: writer role not authorized")}}
 return nil
}
func wirelessPreservedMatches(ctx context.Context,tx pgx.Tx,plan sensorsor.BatchSQL)error{
 var ok bool
 if e:=tx.QueryRow(ctx,"SELECT EXISTS(SELECT 1 FROM pathfinder.sensor_batch WHERE batch_id=$1::text::uuid AND preserved_at=$2::timestamptz)",plan.BatchUUID,localPGTime(plan.PreservedAt)).Scan(&ok);e!=nil{return e}
 if !ok{return errors.New("C1 wireless: preserved timestamp conflict")};return nil
}

func commitWirelessOriginalCandidate[T w.Facts](ctx context.Context,conn *pgx.Conn,directory,key string,sensor LiveSensor,maxRecords int)(replay bool,err error){
 if ctx==nil||conn==nil||maxRecords<1||maxRecords>ws.MaxRecords{return false,errors.New("C1 wireless: invalid writer")}
 meta,plan,err:=wirelessOriginalPlan[T](directory,key,sensor);if err!=nil{return false,err}
 tx,err:=conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.ReadCommitted});if err!=nil{return false,err};defer tx.Rollback(context.Background())
 if err=wirelessCandidateDB(ctx,tx,true);err!=nil{return false,err}
 // Take the stream floor before the original identity lock. Exact
 // receipt bounds are independently checked before commit.
 if _,err=tx.Exec(ctx,"SELECT pathfinder.lock_wireless_retention_range($1,$2,$3)",plan.Stream,meta.FirstObservedAt.UnixNano(),meta.LastObservedAt.UnixNano());err!=nil{return false,err}
 plans:=[]sensorsor.BatchSQL{plan}
 if err=lockBulkOriginals(ctx,tx,plans);err!=nil{return false,err}
 states,segment,err:=inspectBulkOriginals(ctx,tx,plans);if err!=nil{return false,err}
 switch states[0]{
 case SQLComplete:
  if !segment{return false,errLiveOriginalConflict}
  if err=wirelessPreservedMatches(ctx,tx,plan);err!=nil{return false,err};replay=true
 case SQLNew:
  if !segment{if err=registerBulkSegment(ctx,tx,plan);err!=nil{return false,err}}
  if err=registerBulkBatches(ctx,tx,plans);err!=nil{return false,err}
 default:return false,fmt.Errorf("C1 wireless: refuse %s original",states[0])
 }
 var window *ws.Window[T]
 var bounds wirelessOriginalBounds
 flush:=func()error{
  if window==nil||window.Len()==0{return nil}
  if !replay{if e:=window.WriteCandidate(ctx,tx);e!=nil{return e}}
  window=nil;return nil
 }
 actual,err:=sensoringest.VisitReadyRecords(ctx,directory,key,func(m sensoringest.ReadyReceipt,ordinal int,raw []byte)error{
  if m!=meta||ordinal!=bounds.n+1{return errors.New("C1 wireless: receipt or ordinal changed")}
  if window!=nil&&window.Len()>=maxRecords{if e:=flush();e!=nil{return e}}
  start:=func()error{var e error;window,e=ws.NewWindow[T](sensor.SensorUUID,plan.BatchUUID,sensor.SensorID,int64(ordinal));return e}
  if window==nil{if e:=start();e!=nil{return e}}
  if e:=window.Append(int64(ordinal),raw);errors.Is(e,ws.ErrCapacity){
   if window.Len()==0{return e};if e=flush();e!=nil{return e};if e=start();e!=nil{return e}
   if e=window.Append(int64(ordinal),raw);e!=nil{return e}
  }else if e!=nil{return e}
  return bounds.add(raw)
 })
 if err!=nil{return false,err}
 if actual!=meta||!bounds.matches(meta){return false,errors.New("C1 wireless: source range or receipt mismatch")}
 if err=flush();err!=nil{return false,err}
 if !replay{if err=completeBulkBatches(ctx,tx,plans);err!=nil{return false,err}}
 if err=tx.Commit(ctx);err!=nil{return false,fmt.Errorf("C1 wireless: commit uncertain; reconcile original: %w",err)}
 return replay,nil
}

// Returns the verified exact READY receipt only after the entire original
// and committed evidence have passed. This return is NOT a durable B
// checkpoint or proof file; existing live proof gates stay closed.
func verifyWirelessOriginalCandidate[T w.Facts](ctx context.Context,conn *pgx.Conn,directory,key string,sensor LiveSensor,maxRecords int)(sensoringest.ReadyReceipt,error){
 var zero sensoringest.ReadyReceipt
 if ctx==nil||conn==nil||maxRecords<1||maxRecords>ws.MaxRecords{return zero,errors.New("C1 wireless: invalid verifier")}
 meta,plan,err:=wirelessOriginalPlan[T](directory,key,sensor);if err!=nil{return zero,err}
 tx,err:=conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.RepeatableRead,AccessMode:pgx.ReadOnly});if err!=nil{return zero,err};defer tx.Rollback(context.Background())
 if err=wirelessCandidateDB(ctx,tx,false);err!=nil{return zero,err}
 states,segment,err:=inspectBulkOriginals(ctx,tx,[]sensorsor.BatchSQL{plan});if err!=nil{return zero,err}
 if states[0]!=SQLComplete||!segment{return zero,errLiveOriginalNotCommitted}
 if err=wirelessPreservedMatches(ctx,tx,plan);err!=nil{return zero,err}
 v,err:=ws.NewVerifyCandidateBatch[T](ctx,tx,sensor.SensorUUID,plan.BatchUUID,sensor.SensorID,int64(meta.RecordCount));if err!=nil{return zero,err}
 var bounds wirelessOriginalBounds
 var raw [][]byte
 size:=0
 // Dictionary child amplification may require smaller B windows than A.
 // Capacity is nonmutating; split only that error, never a mismatch.
 var compare func([][]byte)error
 compare=func(lines [][]byte)error{
  e:=v.VerifyWindow(ctx,lines)
  if errors.Is(e,ws.ErrCapacity)&&len(lines)>1{mid:=len(lines)/2;if e=compare(lines[:mid]);e!=nil{return e};return compare(lines[mid:])}
  return e
 }
 flush:=func()error{
  if len(raw)==0{return nil}
  if e:=compare(raw);e!=nil{return e}
  clear(raw);raw=raw[:0];size=0;return nil
 }
 actual,err:=sensoringest.VisitReadyRecords(ctx,directory,key,func(m sensoringest.ReadyReceipt,ordinal int,line []byte)error{
  if m!=meta||ordinal!=bounds.n+1||len(line)+1>ws.MaxSourceBytes{return ws.ErrReadback}
  if len(raw)>=maxRecords||len(line)+1>ws.MaxSourceBytes-size{if e:=flush();e!=nil{return e}}
  raw=append(raw,append([]byte(nil),line...));size+=len(line)+1
  return bounds.add(line)
 })
 if err!=nil{return zero,err}
 if actual!=meta||!bounds.matches(meta){return zero,ws.ErrReadback}
 if err=flush();err!=nil{return zero,err}
 if err=v.Finish(ctx);err!=nil{return zero,err}
 if err=tx.Commit(ctx);err!=nil{return zero,err}
 return meta,nil
}
