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
  if meta.Stream==sensoringest.Observations&&meta.SchemaVersion=="6"{rec,err=sensoringest.ValidateV6Observation(raw,sensor.SensorID)}else{rec,err=sensoringest.Validate(meta.Stream,raw,sensor.SensorID)}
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
