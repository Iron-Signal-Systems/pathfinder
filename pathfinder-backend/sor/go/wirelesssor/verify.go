package wirelesssor

import (
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/json"
 "errors"
 "fmt"
 "time"

 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
 "github.com/jackc/pgx/v5"
 "github.com/jackc/pgx/v5/pgtype"
)

var ErrReadback=errors.New("wireless independent relational readback mismatch")

// VerifyCandidateBatch is an independent read-only snapshot reader. It
// does not reuse A's projection, COPY stages, fact IDs or projected rows.
// The caller supplies independently traversed canonical source windows in
// original ordinal order. No custody proof or completion marker is emitted.
type VerifyCandidateBatch[T w.Facts] struct {
 tx pgx.Tx
 sensor,batch pgtype.UUID
 sensorKey,batchText,prefix string
 next,total int64
 verified,maxOrdinal int64
 sparse bool
}

func NewVerifyCandidateBatch[T w.Facts](ctx context.Context,tx pgx.Tx,sensorUUID,batchUUID,sensorKey string,total int64)(*VerifyCandidateBatch[T],error){
 if ctx==nil||tx==nil||total<1||total>1_000_000||sensorKey==""{return nil,ErrReadback}
 var db,iso,ro string
 if e:=tx.QueryRow(ctx,"SELECT current_database(),current_setting('transaction_isolation'),current_setting('transaction_read_only')").Scan(&db,&iso,&ro);e!=nil{return nil,e}
 if db!="pathfinder_c1_clone"||iso!="repeatable read"||ro!="on"{return nil,errors.New("wireless B requires authorized repeatable-read read-only snapshot")}
 s,e:=uuid(sensorUUID);if e!=nil{return nil,e};b,e:=uuid(batchUUID);if e!=nil{return nil,e}
 if s.String()!=sensorUUID||b.String()!=batchUUID{return nil,ErrReadback}
 // Check original relational identity; source digest/completion and exact
 // receiver custody remain the outer B service's responsibility.
 var k,stream,version string;var count int64
 e=tx.QueryRow(ctx,"SELECT s.sensor_key,b.stream,b.schema_version,b.record_count FROM pathfinder.sensor_batch b JOIN pathfinder.sensor s USING(sensor_id) WHERE b.batch_id=$1 AND b.sensor_id=$2",b,s).Scan(&k,&stream,&version,&count)
 if e!=nil{return nil,e};if k!=sensorKey||stream!=w.Stream[T]()||version!="1"||count!=total{return nil,ErrReadback}
 return &VerifyCandidateBatch[T]{tx:tx,sensor:s,batch:b,sensorKey:sensorKey,batchText:batchUUID,prefix:families[stream].prefix,next:1,total:total,maxOrdinal:total},nil
}

type measures struct{n *int64;lo,hi *int32;sum *int64}
func (m *measures)dest()[]any{return []any{&m.n,&m.lo,&m.hi,&m.sum}}
func (m measures)record()(*w.Measurement,error){
 if m.n==nil&&m.lo==nil&&m.hi==nil&&m.sum==nil{return nil,nil}
 if m.n==nil||m.lo==nil||m.hi==nil||m.sum==nil{return nil,ErrReadback}
 return &w.Measurement{Count:*m.n,MinimumDBM:*m.lo,MaximumDBM:*m.hi,SumDBM:*m.sum},nil
}
type readObservation[T w.Facts] struct{record w.Record[T];fact int64}

// VerifyWindow verifies exactly the next contiguous source records. No
// per-record SQL round trip. A failed comparison invalidates this B attempt.
// Each source window and loaded dictionary child set is bounded.
func (v *VerifyCandidateBatch[T]) VerifyWindow(ctx context.Context,raw [][]byte)error{
 return v.VerifyRun(ctx,v.next,raw)
}

// Mixed source runs retain their original ordinals and UUIDs. Only the
// independent outer selection may skip expired ordinals. Finish still
// rejects any extra relational row, including a row in a skipped gap.
func NewVerifyMixedCandidateBatch[T w.Facts](ctx context.Context,tx pgx.Tx,sensorUUID,batchUUID,sensorKey string,retained,original int64)(*VerifyCandidateBatch[T],error){
 if original<=retained||original>1000000{return nil,ErrReadback}
 v,e:=NewVerifyCandidateBatch[T](ctx,tx,sensorUUID,batchUUID,sensorKey,retained);if e!=nil{return nil,e}
 v.sparse=true;v.maxOrdinal=original;return v,nil
}
func(v *VerifyCandidateBatch[T])VerifyRun(ctx context.Context,first int64,raw [][]byte)error{
 if len(raw)<1||len(raw)>MaxRecords||first<v.next||!v.sparse&&first!=v.next||int64(len(raw))>v.total-v.verified||first>v.maxOrdinal-int64(len(raw))+1{return ErrReadback}
 size:=0
 var low,high time.Time
 for _,line:=range raw{
  if len(line)+1>MaxSourceBytes-size{return ErrCapacity};size+=len(line)+1
  x,e:=w.Decode[T](line,v.sensorKey);if e!=nil{return e}
  t:=time.Unix(0,x.WindowStartNS).UTC();d:=time.Date(t.Year(),t.Month(),t.Day(),0,0,0,0,time.UTC)
  if low.IsZero()||d.Before(low){low=d};if high.IsZero()||d.After(high){high=d}
 }
 last:=first+int64(len(raw))-1
 q:="SELECT cohort_day,observation_id,sensor_id,batch_id,stream,source_ordinal,window_start_ns,window_seconds,first_ns,last_ns,report_count,capture_instance,interface_name,interface_index,radio_id,capture_method,timestamp_source,kind,decode_state,rssi_count,rssi_min,rssi_max,rssi_sum,tx_count,tx_min,tx_max,tx_sum,fact_id FROM pathfinder."+v.prefix+"_observation WHERE cohort_day BETWEEN $1::date AND $2::date AND batch_id=$3 AND source_ordinal BETWEEN $4 AND $5 ORDER BY source_ordinal LIMIT $6"
 rows,e:=v.tx.Query(ctx,q,low,high,v.batch,first,last,len(raw)+1);if e!=nil{return e}
 defer rows.Close()
 got:=make([]readObservation[T],0,len(raw));ids:=make([]int64,0);seen:=map[int64]bool{}
 for rows.Next(){
  if len(got)>=len(raw){return ErrReadback}
  var x readObservation[T];r:=&x.record
  var day time.Time;var id,s,b pgtype.UUID;var stream string;var ordinal int64;var rss,tx measures
  dest:=[]any{&day,&id,&s,&b,&stream,&ordinal,&r.WindowStartNS,&r.WindowSeconds,&r.FirstNS,&r.LastNS,&r.Count,&r.CaptureInstance,&r.InterfaceName,&r.InterfaceIndex,&r.RadioID,&r.CaptureMethod,&r.TimestampSource,&r.Kind,&r.DecodeState}
  dest=append(dest,rss.dest()...);dest=append(dest,tx.dest()...);dest=append(dest,&x.fact)
  if e=rows.Scan(dest...);e!=nil{return e}
  if ordinal!=first+int64(len(got))||id!=sourceID(v.batchText,ordinal)||s!=v.sensor||b!=v.batch||stream!=w.Stream[T](){return ErrReadback}
  d:=time.Unix(0,r.WindowStartNS).UTC();if day.Format("2006-01-02")!=d.Format("2006-01-02"){return ErrReadback}
  r.SchemaVersion=1;r.SensorID=v.sensorKey
  if r.RSSI,e=rss.record();e!=nil{return e};if r.TxPower,e=tx.record();e!=nil{return e}
  if !seen[x.fact]{seen[x.fact]=true;ids=append(ids,x.fact)}
  got=append(got,x)
 }
 if e=rows.Err();e!=nil{return e};rows.Close()
 if len(got)!=len(raw){return ErrReadback}
 facts,e:=readFacts[T](ctx,v.tx,ids);if e!=nil{return e}
 for i,x:=range got{
  fact,ok:=facts[x.fact];if !ok{return ErrReadback}
  x.record.Facts=fact
  encoded,e:=w.Encode(x.record);if e!=nil{return e}
  if !bytes.Equal(encoded,raw[i]){return fmt.Errorf("%w at source ordinal %d",ErrReadback,first+int64(i))}
 }
 v.next=last+1;v.verified+=int64(len(raw))
 return nil
}

// Finish catches extra or misplaced source rows outside the requested
// windows. Batch-ordinal indexes avoid a full history row scan. The outer
// B service must separately validate original bytes, bounds and completion.
func (v *VerifyCandidateBatch[T]) Finish(ctx context.Context)error{
 if v.verified!=v.total||!v.sparse&&v.next!=v.total+1{return ErrReadback}
 var n int64
 if e:=v.tx.QueryRow(ctx,"SELECT count(*) FROM pathfinder."+v.prefix+"_observation WHERE batch_id=$1",v.batch).Scan(&n);e!=nil{return e}
 if n!=v.total{return ErrReadback};return nil
}
type readFact[T w.Facts] struct{value T;digest []byte;counts []*int32}

func list[T any](n *int32)([]T,error){
 if n==nil{return nil,nil}
 if *n<0||*n>w.MaxChildren{return nil,ErrReadback}
 return make([]T,0,int(*n)),nil
}
func appendChild[T any](dst *[]T,n *int32,ordinal int32,item T)error{
 if n==nil||ordinal!=int32(len(*dst))||ordinal>=*n{return ErrReadback}
 *dst=append(*dst,item);return nil
}
func complete[T any](v []T,n *int32)bool{
 if n==nil{return v==nil};return v!=nil&&len(v)==int(*n)
}
func addr(k,v,ns *string)(*w.Address,error){
 if k==nil{if v!=nil||ns!=nil{return nil,ErrReadback};return nil,nil}
 return &w.Address{Kind:*k,ValueHex:v,Namespace:ns},nil
}
func readFacts[T w.Facts](ctx context.Context,tx factReadQuery,ids []int64)(map[int64]T,error){
 var t T
 out:=map[int64]T{}
 switch any(t).(type){
 case w.WiFiFacts:
  m,e:=readWiFi(ctx,tx,ids);if e!=nil{return nil,e};for id,f:=range m{out[id]=any(f).(T)}
 case w.ClassicFacts:
  m,e:=readClassic(ctx,tx,ids);if e!=nil{return nil,e};for id,f:=range m{out[id]=any(f).(T)}
 case w.LEFacts:
  m,e:=readLE(ctx,tx,ids);if e!=nil{return nil,e};for id,f:=range m{out[id]=any(f).(T)}
 default:return nil,ErrReadback
 }
 if len(out)!=len(ids){return nil,ErrReadback};return out,nil
}
func finishFacts[T w.Facts](m map[int64]*readFact[T],staged bool,valid func(*readFact[T])bool)(map[int64]T,error){
 out:=make(map[int64]T,len(m))
 for id,f:=range m{
  if !valid(f){return nil,ErrReadback}
  if !staged{
   raw,e:=json.Marshal(f.value);if e!=nil{return nil,e}
   h:=sha256.New();h.Write([]byte("pathfinder-wireless-fact-v1\x00"+w.Stream[T]()+"\x00"));h.Write(raw)
   if !bytes.Equal(h.Sum(nil),f.digest){return nil,ErrReadback}
  }else if f.digest!=nil{return nil,ErrReadback}
  out[id]=f.value
 }
 return out,nil
}
