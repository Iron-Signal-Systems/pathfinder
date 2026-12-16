// Isolated direct-table SQL regression fixture; not part of retained services.
package sensorc1

import(
 "context"
 "crypto/sha256"
 "encoding/binary"
 "encoding/hex"
 "errors"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 ws "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/wirelesssor"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
 "github.com/jackc/pgx/v5"
 "github.com/jackc/pgx/v5/pgtype"
)

// All summary windows divide a UTC hour, and floors are UTC midnights.
// A crossing summary is corruption, not a reason to split its count.
func selectWirelessLate[T w.Facts](ctx context.Context,dir,key string,sensor LiveSensor,meta sensoringest.ReadyReceipt,floor time.Time,emit func(int,[]byte)error)(LateSelection,error){
 var zero LateSelection
 if floor.IsZero()||floor.UTC().Hour()!=0||floor.UTC().Minute()!=0||floor.UTC().Second()!=0||floor.Nanosecond()!=0{return zero,errors.New("wireless UTC-day floor required")}
 out:=LateSelection{Floor:floor.UTC()}
 h:=sha256.New();h.Write([]byte("pathfinder-retention-retained-ordinals-v1\x00"))
 var frame [16]byte
 note:=func(first,last *time.Time,a,z time.Time){if first.IsZero()||a.Before(*first){*first=a};if last.IsZero()||z.After(*last){*last=z}}
 actual,e:=sensoringest.VisitReadyRecords(ctx,dir,key,func(m sensoringest.ReadyReceipt,n int,raw []byte)error{
  if m!=meta||n!=out.OriginalRecords+1{return ws.ErrReadback}
  r,e:=w.Decode[T](raw,sensor.SensorID);if e!=nil{return e}
  first,last:=time.Unix(0,r.FirstNS).UTC(),time.Unix(0,r.LastNS).UTC()
  out.OriginalRecords++;note(&out.OriginalFirst,&out.OriginalLast,first,last)
  if first.Before(floor){if !last.Before(floor){return errors.New("wireless summary crosses retention floor")};out.ExpiredRecords++;return nil}
  out.RetainedRecords++;note(&out.RetainedFirst,&out.RetainedLast,first,last)
  binary.BigEndian.PutUint64(frame[:8],uint64(n));binary.BigEndian.PutUint64(frame[8:],uint64(len(raw)));h.Write(frame[:]);h.Write(raw)
  if emit!=nil{return emit(n,raw)};return nil
 })
 if e!=nil{return zero,e}
 if actual!=meta||out.OriginalRecords!=meta.RecordCount||!out.OriginalFirst.Equal(meta.FirstObservedAt)||!out.OriginalLast.Equal(meta.LastObservedAt){return zero,ws.ErrReadback}
 out.OrdinalDigest=hex.EncodeToString(h.Sum(nil));return out,nil
}
func wirelessMixedPlan(original sensorsor.BatchSQL,selection LateSelection)sensorsor.BatchSQL{
 original.Evidence=sensorsor.NewRelationalNative();original.Evidence.Count=selection.RetainedRecords;original.Evidence.First=selection.RetainedFirst;original.Evidence.Last=selection.RetainedLast
 return original
}
func commitWirelessMixed[T w.Facts](ctx context.Context,c *pgx.Conn,dir,key string,sensor LiveSensor)(int,bool,error){
 meta,original,e:=wirelessOriginalPlan[T](dir,key,sensor);if e!=nil{return 0,false,e}
 tx,e:=c.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.ReadCommitted});if e!=nil{return 0,false,e};defer tx.Rollback(context.Background())
 if e=wirelessCandidateDB(ctx,tx,true);e!=nil{return 0,false,e}
 // Floor before natural batch lock, matching the normal path.
 var boundary pgtype.Timestamptz
 if e=tx.QueryRow(ctx,"SELECT pathfinder.lock_sensor_retention_floor($1)",original.Stream).Scan(&boundary);e!=nil{return 0,false,e}
 if e=lockBulkOriginals(ctx,tx,[]sensorsor.BatchSQL{original});e!=nil{return 0,false,e}
 pin,existing,e:=readMixedPin(ctx,tx,original.BatchUUID);if e!=nil{return 0,false,e}
 floor:=pin.Floor
 if !existing{if !boundary.Valid||boundary.InfinityModifier!=pgtype.Finite{return 0,false,nil};floor=boundary.Time.UTC()}
 if !meta.FirstObservedAt.Before(floor)||meta.LastObservedAt.Before(floor){return 0,false,nil}
 sel,e:=selectWirelessLate[T](ctx,dir,key,sensor,meta,floor,nil);if e!=nil{return 0,false,e}
 if sel.RetainedRecords<1||sel.ExpiredRecords<1{return 0,false,ws.ErrReadback}
 plan:=wirelessMixedPlan(original,sel);plans:=[]sensorsor.BatchSQL{plan}
 states,segment,e:=inspectBulkOriginals(ctx,tx,plans);if e!=nil{return 0,false,e}
 if existing{if states[0]!=SQLComplete||!segment||!pin.matches(sel){return 0,false,ws.ErrReadback};if e=wirelessPreservedMatches(ctx,tx,plan);e!=nil{return 0,false,e};return sel.RetainedRecords,true,tx.Commit(ctx)}
 if states[0]!=SQLNew{return 0,false,errLiveOriginalConflict}
 if !segment{if e=registerBulkSegment(ctx,tx,plan);e!=nil{return 0,false,e}}
 tag,e:=tx.Exec(ctx,`INSERT INTO pathfinder.sensor_batch(batch_id,sensor_id,stream,wire_batch_id,schema_version,payload_sha256,payload_bytes,record_count,preserved_at,custody_reference,segment_id,first_observed_at,last_observed_at,retention_mixed_floor,retention_original_records,retention_ordinal_sha256)
 VALUES($1::text::uuid,$2::text::uuid,$3,$4,$5,$6,$7,$8,$9,$10,$11::text::uuid,$12,$13,$14,$15,$16)`,
 plan.BatchUUID,plan.SensorUUID,plan.Stream,plan.WireBatchID,plan.SchemaVersion,plan.SHA,plan.Bytes,sel.RetainedRecords,localPGTime(plan.PreservedAt),plan.Reference,plan.SegmentUUID,localPGTime(sel.RetainedFirst),localPGTime(sel.RetainedLast),floor,sel.OriginalRecords,sel.OrdinalDigest)
 if e!=nil{return 0,false,e};if tag.RowsAffected()!=1{return 0,false,ws.ErrConflict}
 var win *ws.Window[T];next:=0
 flush:=func()error{if win==nil{return nil};if e:=win.WriteCandidate(ctx,tx);e!=nil{return e};win=nil;return nil}
 actual,e:=selectWirelessLate[T](ctx,dir,key,sensor,meta,floor,func(n int,raw []byte)error{
  if win!=nil&&(n!=next||win.Len()>=ws.MaxRecords){if e:=flush();e!=nil{return e}}
  start:=func()error{var e error;win,e=ws.NewWindow[T](sensor.SensorUUID,plan.BatchUUID,sensor.SensorID,int64(n));return e}
  if win==nil{if e:=start();e!=nil{return e}}
  if e:=win.Append(int64(n),raw);errors.Is(e,ws.ErrCapacity){
   if win.Len()==0{return e};if e=flush();e!=nil{return e};if e=start();e!=nil{return e};if e=win.Append(int64(n),raw);e!=nil{return e}
  }else if e!=nil{return e}
  next=n+1;return nil
 })
 if e!=nil{return 0,false,e};if actual!=sel{return 0,false,ws.ErrReadback}
 if e=flush();e!=nil{return 0,false,e};if e=completeBulkBatches(ctx,tx,plans);e!=nil{return 0,false,e}
 if e=tx.Commit(ctx);e!=nil{return 0,false,e};return sel.RetainedRecords,true,nil
}

func verifyWirelessMixed[T w.Facts](ctx context.Context,c *pgx.Conn,dir,key string,sensor LiveSensor,pin mixedBatchPin)(sensoringest.MixedDisposition,error){
 var zero sensoringest.MixedDisposition
 meta,original,e:=wirelessOriginalPlan[T](dir,key,sensor);if e!=nil{return zero,e}
 tx,e:=c.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.RepeatableRead,AccessMode:pgx.ReadOnly});if e!=nil{return zero,e};defer tx.Rollback(context.Background())
 actualPin,ok,e:=readMixedPin(ctx,tx,original.BatchUUID);if e!=nil{return zero,e};if !ok||actualPin!=pin{return zero,ws.ErrReadback}
 v,e:=ws.NewVerifyMixedCandidateBatch[T](ctx,tx,sensor.SensorUUID,original.BatchUUID,sensor.SensorID,int64(pin.Retained),int64(pin.Original));if e!=nil{return zero,e}
 var lines [][]byte;size,first,next:=0,0,0
 var compare func(int,[][]byte)error
 compare=func(n int,raw [][]byte)error{e:=v.VerifyRun(ctx,int64(n),raw);if errors.Is(e,ws.ErrCapacity)&&len(raw)>1{mid:=len(raw)/2;if e=compare(n,raw[:mid]);e!=nil{return e};return compare(n+mid,raw[mid:])};return e}
 flush:=func()error{if len(lines)==0{return nil};if e:=compare(first,lines);e!=nil{return e};clear(lines);lines=lines[:0];size=0;return nil}
 sel,e:=selectWirelessLate[T](ctx,dir,key,sensor,meta,pin.Floor,func(n int,raw []byte)error{
  if len(lines)>0&&(n!=next||len(lines)>=ws.MaxRecords||len(raw)+1>ws.MaxSourceBytes-size){if e:=flush();e!=nil{return e}}
  if len(lines)==0{first=n};lines=append(lines,append([]byte(nil),raw...));size+=len(raw)+1;next=n+1;return nil
 })
 if e!=nil{return zero,e};if !pin.matches(sel){return zero,ws.ErrReadback}
 if e=flush();e!=nil{return zero,e};if e=v.Finish(ctx);e!=nil{return zero,e}
 plan:=wirelessMixedPlan(original,sel);states,segment,e:=inspectBulkOriginals(ctx,tx,[]sensorsor.BatchSQL{plan});if e!=nil{return zero,e}
 if states[0]!=SQLComplete||!segment{return zero,ws.ErrReadback}
 if e=wirelessPreservedMatches(ctx,tx,plan);e!=nil{return zero,e}
 d,e:=sensoringest.NewMixedDisposition(meta,pin.Floor,sel.RetainedRecords,sel.ExpiredRecords,sel.OrdinalDigest);if e!=nil{return zero,e}
 if e=tx.Commit(ctx);e!=nil{return zero,e};return d,nil
}

func expireWirelessUnadmitted[T w.Facts](ctx context.Context,c *pgx.Conn,dir,key string,sensor LiveSensor)(bool,error){
 meta,plan,e:=wirelessOriginalPlan[T](dir,key,sensor);if e!=nil{return false,e}
 var floor pgtype.Timestamptz;var absent bool
 q:="SELECT NOT EXISTS(SELECT 1 FROM pathfinder.sensor_batch WHERE batch_id=$1::text::uuid),(SELECT admitted_from FROM pathfinder.sensor_retention_floor WHERE stream=$2)"
 if e=c.QueryRow(ctx,q,plan.BatchUUID,plan.Stream).Scan(&absent,&floor);e!=nil{return false,e}
 if !absent||!floor.Valid||floor.InfinityModifier!=pgtype.Finite||!meta.LastObservedAt.Before(floor.Time){return false,nil}
 sel,e:=selectWirelessLate[T](ctx,dir,key,sensor,meta,floor.Time,nil);if e!=nil{return false,e}
 if sel.ExpiredRecords!=meta.RecordCount||sel.RetainedRecords!=0{return false,ws.ErrReadback}
 var current pgtype.Timestamptz
 if e=c.QueryRow(ctx,q,plan.BatchUUID,plan.Stream).Scan(&absent,&current);e!=nil{return false,e}
 return absent&&current.Valid&&current.InfinityModifier==pgtype.Finite&&!current.Time.Before(floor.Time),nil
}
func processWirelessLateA(ctx context.Context,c *pgx.Conn,dir,key string,sensor LiveSensor,r sensoringest.ReadyReceipt)(int,bool,error){
 switch string(r.Stream){
 case "wifi":return commitWirelessMixed[w.WiFiFacts](ctx,c,dir,key,sensor)
 case "bluetooth_classic":return commitWirelessMixed[w.ClassicFacts](ctx,c,dir,key,sensor)
 case "bluetooth_le":return commitWirelessMixed[w.LEFacts](ctx,c,dir,key,sensor)
 };return 0,false,sensoringest.ErrUnsupported
}
type liveMixedOutcome struct{Retained int}
func(e *liveMixedOutcome)Error()string{return "C1 live: mixed original retained subset complete"}
var errLiveExpiredDisposition=errors.New("C1 live: original independently verified as expired, not indexed")

func processWirelessLateB(ctx context.Context,c *pgx.Conn,dir,proofRoot,key string,sensor LiveSensor,r sensoringest.ReadyReceipt)(bool,error){
 id:=sensorsor.ID("receiver-live-batch-v1",sensor.SensorUUID,string(r.Stream),r.BatchID)
 pin,ok,e:=readMixedPin(ctx,c,id);if e!=nil{return false,e}
 if ok{
   var d sensoringest.MixedDisposition
   switch string(r.Stream){
   case "wifi":d,e=verifyWirelessMixed[w.WiFiFacts](ctx,c,dir,key,sensor,pin)
   case "bluetooth_classic":d,e=verifyWirelessMixed[w.ClassicFacts](ctx,c,dir,key,sensor,pin)
   case "bluetooth_le":d,e=verifyWirelessMixed[w.LEFacts](ctx,c,dir,key,sensor,pin)
   }
   if e!=nil{return false,e};if e=sensoringest.PublishMixedProof(proofRoot,key,r,d);e!=nil{return false,e}
   return false,&liveMixedOutcome{Retained:pin.Retained}
 }
 done,e:=processWirelessB(ctx,c,dir,key,sensor,r);if e!=nil||done{return done,e}
 var expired bool
 switch string(r.Stream){
 case "wifi":expired,e=expireWirelessUnadmitted[w.WiFiFacts](ctx,c,dir,key,sensor)
 case "bluetooth_classic":expired,e=expireWirelessUnadmitted[w.ClassicFacts](ctx,c,dir,key,sensor)
 case "bluetooth_le":expired,e=expireWirelessUnadmitted[w.LEFacts](ctx,c,dir,key,sensor)
 }
 if e!=nil||!expired{return false,e}
 if e=sensoringest.PublishExpirationProof(proofRoot,key,r);e!=nil{return false,e}
 return false,errLiveExpiredDisposition
}
