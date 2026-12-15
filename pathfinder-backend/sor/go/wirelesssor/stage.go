package wirelesssor

import (
 "context"
 "errors"
 "strconv"
 "strings"
 "time"

 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
 "github.com/jackc/pgx/v5"
 "github.com/jackc/pgx/v5/pgtype"
)

// StageWindow retains only bounded typed rows. No hash, JSON re-encoding,
// persistent dictionary or temporary SQL tables. Caller owns transaction.
type StageWindow[T w.Facts] struct{
 sensor,batch pgtype.UUID
 batchText,sensorKey string
 next int64
 bytes,children int
 rows [][]any
 childRows map[string][][]any
 first,last int64
}
func NewStageWindow[T w.Facts](sensorUUID,batchUUID,sensorKey string,first int64)(*StageWindow[T],error){
 s,e:=uuid(sensorUUID);if e!=nil{return nil,e};b,e:=uuid(batchUUID);if e!=nil{return nil,e}
 if first<1||first>1_000_000||sensorKey==""||b.String()!=batchUUID||s.String()!=sensorUUID{return nil,errors.New("invalid staging identity")}
 return &StageWindow[T]{sensor:s,batch:b,batchText:batchUUID,sensorKey:sensorKey,next:first,childRows:make(map[string][][]any)},nil
}
func(a *StageWindow[T])Len()int{return len(a.rows)}
func(a *StageWindow[T])Bounds()(int64,int64){return a.first,a.last}
func(a *StageWindow[T])Append(ordinal int64,raw []byte)error{
 if ordinal!=a.next||ordinal>1_000_000{return errors.New("wireless staging ordinal discontinuity")}
 if len(a.rows)>=MaxRecords||len(raw)+1>MaxSourceBytes-a.bytes{return ErrCapacity}
 r,e:=w.Decode[T](raw,a.sensorKey);if e!=nil{return e}
 f,e:=projectTyped(r.Facts);if e!=nil{return e}
 n:=0;for _,rows:=range f.children{n+=len(rows)}
 if n>MaxChildren-a.children{return ErrCapacity}
 at:=time.Unix(0,r.WindowStartNS).UTC()
 day:=time.Date(at.Year(),at.Month(),at.Day(),0,0,0,0,time.UTC)
 id:=sourceID(a.batchText,ordinal)
 row:=[]any{day,id,a.sensor,a.batch,ordinal,r.WindowStartNS,r.WindowSeconds,r.FirstNS,r.LastNS,r.Count,r.CaptureInstance,r.InterfaceName,value(r.InterfaceIndex),value(r.RadioID),r.CaptureMethod,r.TimestampSource,r.Kind,r.DecodeState}
 row=append(row,measurement(r.RSSI)...);row=append(row,measurement(r.TxPower)...)
 row=append(row,f.scalar...)
 for name,rows:=range f.children{for _,child:=range rows{a.childRows[name]=append(a.childRows[name],append([]any{id},child...))}}
 if len(a.rows)==0||r.FirstNS<a.first{a.first=r.FirstNS}
 if len(a.rows)==0||r.LastNS>a.last{a.last=r.LastNS}
 a.rows=append(a.rows,row);a.bytes+=len(raw)+1;a.children+=n;a.next++
 return nil
}
func(a *StageWindow[T])Copy(ctx context.Context,tx pgx.Tx)error{return a.CopyInto(ctx,tx,"pathfinder_a_stage")}
func validStageSchema(schema string)bool{
 if schema=="pathfinder_a_stage"{return true}
 const prefix="pathfinder_slot_lab_"
 if !strings.HasPrefix(schema,prefix){return false}
 n,e:=strconv.Atoi(strings.TrimPrefix(schema,prefix))
 return e==nil&&n>=1&&n<=32&&schema==prefix+strconv.Itoa(n)
}
// Caller owns the reservation and generation fence.
func(a *StageWindow[T])CopyInto(ctx context.Context,tx pgx.Tx,schema string)error{
 if ctx==nil||tx==nil||a.Len()==0||!validStageSchema(schema){return errors.New("invalid wireless staging COPY")}
 spec:=families[w.Stream[T]()]
 copyTable:=func(table string,cols []string,rows [][]any)error{
  // Child amplification bounded across window, split into 4096 rows per
  // COPY. Field sizes are bounded by the wireless wire contract.
  for start:=0;start<len(rows);{
   end:=min(start+MaxRecords,len(rows))
   n,e:=tx.CopyFrom(ctx,pgx.Identifier{schema,table},cols,pgx.CopyFromRows(rows[start:end]))
   if e!=nil{return e};if n!=int64(end-start){return errors.New("short wireless staging COPY")}
   start=end
  };return nil
 }
 cols:=append(append([]string(nil),observationCols...),spec.fields...)
 if e:=copyTable(spec.prefix+"_observation",cols,a.rows);e!=nil{return e}
 for _,c:=range spec.children{if e:=copyTable(c.name,with("observation_id",c.cols),a.childRows[c.name]);e!=nil{return e}}
 return nil
}
