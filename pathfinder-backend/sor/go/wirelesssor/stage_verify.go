package wirelesssor

import(
 "bytes"
 "context"
 "fmt"
 "strings"
 "time"

 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
 "github.com/jackc/pgx/v5"
 "github.com/jackc/pgx/v5/pgtype"
)

type factReadQuery interface{Query(context.Context,string,...any)(pgx.Rows,error)}
// Reuse the independent inverse mapping against inline staging facts.
// Only fixed inverse queries enter this adapter. Numeric source ordinals
// replace dictionary IDs within one exact batch. No dictionary hash exists
// in A. Child joins bind observation UUID to the same batch.
type stageFactReader struct{tx pgx.Tx;batch pgtype.UUID;spec family;schema string}
func isStageFactReader(q factReadQuery)bool{_,ok:=q.(stageFactReader);return ok}
func(s stageFactReader)Query(ctx context.Context,q string,args ...any)(pgx.Rows,error){
 parent:=s.spec.prefix+"_observation"
 old:=" FROM pathfinder."+s.spec.prefix+"_fact WHERE fact_id=ANY($1)"
 arg:=fmt.Sprintf("$%d",len(args)+1)
 if strings.Contains(q,old){
  q=strings.Replace(q,old," FROM pathfinder_a_stage."+parent+" WHERE batch_id="+arg+" AND source_ordinal=ANY($1)",1)
  q=strings.Replace(q,"SELECT fact_id,fact_sha256,","SELECT source_ordinal,NULL::bytea,",1)
 }else{
  found:=false
  for _,c:=range s.spec.children{
   old=" FROM pathfinder."+c.name+" WHERE fact_id=ANY($1)"
   if !strings.Contains(q,old){continue}
   q=strings.Replace(q,old," FROM (SELECT o.source_ordinal,d.* FROM pathfinder_a_stage."+c.name+" d JOIN pathfinder_a_stage."+parent+" o USING(observation_id) WHERE o.batch_id="+arg+" AND o.source_ordinal=ANY($1)) stage_child",1)
   q=strings.ReplaceAll(q,"fact_id","source_ordinal");found=true;break
  }
  if !found{return nil,ErrReadback}
 }
 if !validStageSchema(s.schema){return nil,ErrReadback}
 q=strings.ReplaceAll(q,"pathfinder_a_stage.",s.schema+".")
 return s.tx.Query(ctx,q,append(args,s.batch)...)
}

type StageVerifier[T w.Facts] struct{
 tx pgx.Tx
 sensor,batch pgtype.UUID
 sensorKey,batchText string
 spec family
 schema string
 next,total int64
 first,last int64
}
func NewStageVerifier[T w.Facts](ctx context.Context,tx pgx.Tx,sensorUUID,batchUUID,sensorKey string,total int64)(*StageVerifier[T],error){
 return NewStageVerifierIn[T](ctx,tx,sensorUUID,batchUUID,sensorKey,total,"pathfinder_a_stage")
}
func NewStageVerifierIn[T w.Facts](ctx context.Context,tx pgx.Tx,sensorUUID,batchUUID,sensorKey string,total int64,schema string)(*StageVerifier[T],error){
 if ctx==nil||tx==nil||total<1||total>1_000_000||sensorKey==""||!validStageSchema(schema){return nil,ErrReadback}
 var safe bool
 if e:=tx.QueryRow(ctx,"SELECT current_database()='pathfinder_c1_clone' AND current_setting('transaction_isolation')='repeatable read' AND current_setting('transaction_read_only')='on'").Scan(&safe);e!=nil{return nil,e};if !safe{return nil,ErrReadback}
 s,e:=uuid(sensorUUID);if e!=nil{return nil,e};b,e:=uuid(batchUUID);if e!=nil{return nil,e}
 return &StageVerifier[T]{tx:tx,sensor:s,batch:b,sensorKey:sensorKey,batchText:batchUUID,spec:families[w.Stream[T]()],schema:schema,next:1,total:total},nil
}
// Read ordered bounded parent rows, then exact inline fact fields and
// ordered children via the independent inverse map. Compare canonical
// reconstructed wire records, never A's projected row representation.
func(v *StageVerifier[T])VerifyWindow(ctx context.Context,raw [][]byte)error{
 if len(raw)<1||len(raw)>MaxRecords||int64(len(raw))>v.total-v.next+1{return ErrReadback}
 size:=0;for _,line:=range raw{size+=len(line)+1;if size>MaxSourceBytes{return ErrCapacity}}
 end:=v.next+int64(len(raw))-1
 q:="SELECT cohort_day,observation_id,sensor_id,batch_id,stream,source_ordinal,window_start_ns,window_seconds,first_ns,last_ns,report_count,capture_instance,interface_name,interface_index,radio_id,capture_method,timestamp_source,kind,decode_state,rssi_count,rssi_min,rssi_max,rssi_sum,tx_count,tx_min,tx_max,tx_sum FROM "+v.schema+"."+v.spec.prefix+"_observation WHERE batch_id=$1 AND source_ordinal BETWEEN $2 AND $3 ORDER BY source_ordinal LIMIT $4"
 rows,e:=v.tx.Query(ctx,q,v.batch,v.next,end,len(raw)+1);if e!=nil{return e};defer rows.Close()
 got:=make([]w.Record[T],0,len(raw));ids:=make([]int64,0,len(raw))
 for rows.Next(){
  if len(got)>=len(raw){return ErrReadback}
  var r w.Record[T];var day time.Time;var id,s,b pgtype.UUID;var stream string;var ordinal int64;var rss,tx measures
  dest:=[]any{&day,&id,&s,&b,&stream,&ordinal,&r.WindowStartNS,&r.WindowSeconds,&r.FirstNS,&r.LastNS,&r.Count,&r.CaptureInstance,&r.InterfaceName,&r.InterfaceIndex,&r.RadioID,&r.CaptureMethod,&r.TimestampSource,&r.Kind,&r.DecodeState}
  dest=append(dest,rss.dest()...);dest=append(dest,tx.dest()...)
  if e=rows.Scan(dest...);e!=nil{return e}
  if ordinal!=v.next+int64(len(got))||id!=sourceID(v.batchText,ordinal)||s!=v.sensor||b!=v.batch||stream!=w.Stream[T](){return ErrReadback}
  if day.Format("2006-01-02")!=time.Unix(0,r.WindowStartNS).UTC().Format("2006-01-02"){return ErrReadback}
  r.SchemaVersion=1;r.SensorID=v.sensorKey
  if r.RSSI,e=rss.record();e!=nil{return e};if r.TxPower,e=tx.record();e!=nil{return e}
  got=append(got,r);ids=append(ids,ordinal)
 }
 if e=rows.Err();e!=nil{return e};rows.Close()
 if len(got)!=len(raw){return ErrReadback}
 facts,e:=readFacts[T](ctx,stageFactReader{tx:v.tx,batch:v.batch,spec:v.spec,schema:v.schema},ids);if e!=nil{return e}
 // Do not advance verifier bounds/state until the entire window matches.
 lo,hi:=v.first,v.last
 for i,r:=range got{
  fact,ok:=facts[ids[i]];if !ok{return ErrReadback};r.Facts=fact
  encoded,e:=w.Encode(r);if e!=nil{return e};if !bytes.Equal(encoded,raw[i]){return fmt.Errorf("%w at source ordinal %d",ErrReadback,ids[i])}
  if v.next==1&&i==0||r.FirstNS<lo{lo=r.FirstNS}
  if v.next==1&&i==0||r.LastNS>hi{hi=r.LastNS}
 }
 v.first,v.last=lo,hi;v.next=end+1;return nil
}
func(v *StageVerifier[T])Finish(ctx context.Context)(int64,int64,error){
 if v.next!=v.total+1{return 0,0,ErrReadback}
 // Positive ordinal constraint + unique(batch,ordinal), exact coverage
 // through total. One indexed negative probe detects trailing extras.
 var extra bool
 if e:=v.tx.QueryRow(ctx,"SELECT EXISTS(SELECT 1 FROM "+v.schema+"."+v.spec.prefix+"_observation WHERE batch_id=$1 AND source_ordinal>$2)",v.batch,v.total).Scan(&extra);e!=nil{return 0,0,e}
 if extra{return 0,0,ErrReadback};return v.first,v.last,nil
}
