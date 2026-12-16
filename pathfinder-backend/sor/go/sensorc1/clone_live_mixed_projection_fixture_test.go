// Isolated direct-table SQL regression fixture; not part of retained services.
package sensorc1

import (
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/binary"
 "encoding/hex"
 "errors"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 v7 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv7"
 "github.com/jackc/pgx/v5"
 "github.com/jackc/pgx/v5/pgtype"
)

// LateSelection describes a fully validated original at one pinned
// admission floor. It is not a relational acceptance or retirement proof.
// OrdinalDigest binds retained record positions AND exact original bytes;
// no second persistent payload, renumbering, or unbounded ordinal list.
type LateSelection struct {
 Floor time.Time
 OriginalRecords, RetainedRecords, ExpiredRecords int
 OriginalFirst, OriginalLast time.Time
 RetainedFirst, RetainedLast time.Time
 OrdinalDigest string
}

// selectLateOriginal streams the original and validates each record before
// forwarding only in-range records. emit is provisional: SQL callers must
// rollback on any error and must hold the stream floor stable until commit.
// B must independently verify projected retained rows before publishing
// a mixed disposition. This function alone does not authorize reclamation.
func selectLateOriginal(ctx context.Context,directory,key string,sensor LiveSensor,floor time.Time,emit func(int,[]byte)error)(LateSelection,error){
 var zero LateSelection
 if ctx==nil||floor.IsZero()||!safeID.MatchString(sensor.SensorID)||!uuidPattern.MatchString(sensor.SensorUUID){return zero,errors.New("C1 live: invalid late selection")}
 floor=floor.UTC()
 out:=LateSelection{Floor:floor}
 h:=sha256.New()
 _,_=h.Write([]byte("pathfinder-retention-retained-ordinals-v1\x00"))
 var frame [16]byte
 note:=func(first,last *time.Time,at time.Time){
  if first.IsZero()||at.Before(*first){*first=at}
  if last.IsZero()||at.After(*last){*last=at}
 }
 receipt,e:=sensoringest.VisitReadyRecords(ctx,directory,key,func(meta sensoringest.ReadyReceipt,ordinal int,raw []byte)error{
  if meta.SensorID!=sensor.SensorID||ordinal!=out.OriginalRecords+1||bytes.IndexByte(raw,'\r')>=0{return errors.New("C1 live: invalid late original framing or identity")}
  var rec sensoringest.Record
  var err error
  if meta.Stream==sensoringest.Observations&&meta.SchemaVersion=="6"{rec,err=sensoringest.ValidateV6Observation(raw,sensor.SensorID)}else if meta.Stream==sensoringest.Observations&&meta.SchemaVersion=="7"{rec,err=sensoringest.ValidateV7Observation(raw,sensor.SensorID)}else{rec,err=sensoringest.Validate(meta.Stream,raw,sensor.SensorID)}
  if err!=nil{return err}
  if rec.SchemaVersion!=meta.SchemaVersion||rec.ObservedAt.IsZero(){return errors.New("C1 live: invalid late record profile")}
  at:=rec.ObservedAt.UTC()
  out.OriginalRecords++
  note(&out.OriginalFirst,&out.OriginalLast,at)
  if at.Before(floor){out.ExpiredRecords++;return nil}
  out.RetainedRecords++
  note(&out.RetainedFirst,&out.RetainedLast,at)
  binary.BigEndian.PutUint64(frame[:8],uint64(ordinal))
  binary.BigEndian.PutUint64(frame[8:],uint64(len(raw)))
  _,_=h.Write(frame[:]);_,_=h.Write(raw)
  if emit!=nil{return emit(ordinal,raw)}
  return nil
 })
 if e!=nil{return zero,e}
 if _,e=liveOriginalPlan(receipt,key,sensor);e!=nil{return zero,e}
 if out.OriginalRecords!=receipt.RecordCount||out.RetainedRecords+out.ExpiredRecords!=out.OriginalRecords{return zero,errors.New("C1 live: late selection count mismatch")}
 if receipt.HasObservedRange()&&(!receipt.FirstObservedAt.Equal(out.OriginalFirst)||!receipt.LastObservedAt.Equal(out.OriginalLast)){return zero,errors.New("C1 live: late original timestamp range differs")}
 out.OrdinalDigest=hex.EncodeToString(h.Sum(nil))
 return out,nil
}


type mixedBatchPin struct{
 Floor time.Time
 Original,Retained int
 Digest string
}

type mixedQuery interface{QueryRow(context.Context,string,...any)pgx.Row}
func readMixedPin(ctx context.Context,q mixedQuery,id string)(mixedBatchPin,bool,error){
 var p mixedBatchPin
 var floor pgtype.Timestamptz
 var original *int
 var digest *string
 e:=q.QueryRow(ctx,`SELECT retention_mixed_floor,retention_original_records,record_count,retention_ordinal_sha256
 FROM pathfinder.sensor_batch WHERE batch_id=$1::text::uuid`,id).Scan(&floor,&original,&p.Retained,&digest)
 if errors.Is(e,pgx.ErrNoRows){return p,false,nil}
 if e!=nil{return p,false,e}
 if !floor.Valid&&original==nil&&digest==nil{return p,false,nil}
 if !floor.Valid||floor.InfinityModifier!=pgtype.Finite||original==nil||digest==nil||*original<=p.Retained||p.Retained<1||!localDigest(*digest){return p,false,errors.New("C1 live: invalid committed mixed metadata")}
 p.Floor=floor.Time.UTC();p.Original=*original;p.Digest=*digest
 return p,true,nil
}
func(p mixedBatchPin)matches(s LateSelection)bool{
 return p.Floor.Equal(s.Floor)&&p.Original==s.OriginalRecords&&p.Retained==s.RetainedRecords&&p.Digest==s.OrdinalDigest
}
func mixedPlan(meta sensoringest.ReadyReceipt,key string,sensor LiveSensor,s LateSelection)(sensorsor.BatchSQL,error){
 p,e:=liveOriginalPlan(meta,key,sensor);if e!=nil{return p,e}
 if s.ExpiredRecords<1||s.RetainedRecords<1||s.OriginalRecords!=meta.RecordCount{return p,errors.New("C1 live: not a mixed original")}
 p.Evidence=sensorsor.NewRelationalNative();p.Evidence.Count=s.RetainedRecords;p.Evidence.First=s.RetainedFirst;p.Evidence.Last=s.RetainedLast
 return p,p.Validate()
}
// Project consecutive retained source runs into bounded COPY/readback
// units. Gaps keep the exact original ordinal and deterministic row ID.
func projectMixed(ctx context.Context,directory,key string,sensor LiveSensor,meta sensoringest.ReadyReceipt,floor time.Time,independent bool,maxRecords,maxBytes int,emit func(liveProjectionChunk)error)(LateSelection,error){
 var zero LateSelection
 if emit==nil||maxRecords<1||maxRecords>liveProjectionRecords||maxBytes<1||maxBytes>liveProjectionSourceBytes{return zero,errors.New("C1 live: invalid mixed projection bounds")}
 p,e:=liveOriginalPlan(meta,key,sensor);if e!=nil{return zero,e}
 var validator v7.Validator
 ev:=sensorsor.NewRelationalNative()
 first,used:=0,0
 flush:=func()error{
  if ev.Count==0{return nil}
  if e:=emit(liveProjectionChunk{First:first,Evidence:ev});e!=nil{return e}
  ev=sensorsor.NewRelationalNative();used=0;first=0
  return nil
 }
 s,e:=selectLateOriginal(ctx,directory,key,sensor,floor,func(ordinal int,raw []byte)error{
  if len(raw)+1>maxBytes{return errors.New("C1 live: mixed record exceeds window")}
  if ev.Count>0&&(ordinal!=first+ev.Count||ev.Count>=maxRecords||len(raw)+1>maxBytes-used){if e:=flush();e!=nil{return e}}
  if ev.Count==0{first=ordinal}
  pc:=sensorsor.Context{SensorUUID:sensor.SensorUUID,BatchUUID:p.BatchUUID,StartOrdinal:first}
  used+=len(raw)+1
  return appendLiveRecord(ev,pc,meta,ordinal,raw,sensor,independent,&validator)
 })
 if e!=nil{return zero,e}
 if e=flush();e!=nil{return zero,e}
 return s,nil
}
