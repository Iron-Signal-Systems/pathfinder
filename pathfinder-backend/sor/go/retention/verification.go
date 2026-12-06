package retention

import (
 "errors"
 "strings"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
)

// BatchPin is read from the canonical SoR sensor_batch, sensor registration,
// and index completion in one snapshot. Never obtain it from sensor input.
// IndexedRecords is zero if A has not committed the completion.
type BatchPin struct {
 SensorKey string
 Stream sensoringest.Stream
 WireBatchID string
 SchemaVersion string
 PayloadSHA256 string
 PayloadBytes int64
 RecordCount int64
 IndexedRecords int64
 MixedFloor *time.Time
 OriginalRecords *int64
 OrdinalDigest *string
}

// VerifyRetiredBatch binds existing B-accepted receiver custody to the
// exact relational batch. No new archive or payload verification is needed.
// A true result is one batch's verification, NOT cohort closure or authority
// to expire data. The caller must use a trusted read-only READY mount and
// revalidate the relevant database cohort under lock before maintenance.
func VerifyRetiredBatch(ready string,p BatchPin)(bool,error){
 key,e:=sensoringest.ReadyKey(p.SensorKey,p.Stream,p.WireBatchID)
 if e!=nil{return false,e}
 if p.PayloadBytes<=0||p.RecordCount<=0||p.IndexedRecords<0||
   len(p.PayloadSHA256)!=64||strings.Trim(p.PayloadSHA256,"0123456789abcdef")!=""{
  return false,errors.New("invalid canonical batch pin")
 }
 if p.IndexedRecords==0{return false,nil}
 if p.IndexedRecords!=p.RecordCount{return false,errors.New("A completion count differs from batch")}
 if e=sensoringest.CheckVerificationRoot(ready);e!=nil{return false,e}
 ok,e:=sensoringest.RetiredComplete(ready,key)
 if e!=nil||!ok{return false,e}
 r,e:=sensoringest.ReadRetiredReceipt(ready,key)
 if e!=nil{return false,e}
 expired,e:=sensoringest.ReadExpiredDisposition(ready,key,r)
 if e!=nil{return false,e}
 if expired{return false,errors.New("expired disposition cannot verify an admitted relational batch")}
 if r.SensorID!=p.SensorKey||r.Stream!=p.Stream||r.BatchID!=p.WireBatchID||
 r.SchemaVersion!=p.SchemaVersion||r.SHA256!=p.PayloadSHA256||
 int64(r.PayloadBytes)!=p.PayloadBytes{
  return false,errors.New("retired receiver receipt differs from canonical batch")
 }
 mixed,hasMixed,e:=sensoringest.ReadMixedDisposition(ready,key,r);if e!=nil{return false,e}
 if p.MixedFloor==nil&&p.OriginalRecords==nil&&p.OrdinalDigest==nil{
  if hasMixed||int64(r.RecordCount)!=p.RecordCount{return false,errors.New("normal retired receipt count or disposition mismatch")}
 }else{
  if p.MixedFloor==nil||p.OriginalRecords==nil||p.OrdinalDigest==nil||!hasMixed||!mixed.Floor.Equal(*p.MixedFloor)||int64(r.RecordCount)!=*p.OriginalRecords||int64(mixed.RetainedRecords)!=p.RecordCount||mixed.OrdinalSHA256!=*p.OrdinalDigest{return false,errors.New("mixed retired disposition differs from canonical batch")}
 }
 return true,nil
}
