package sensorc1

import(
 "context"
 "errors"
 "io"
 "os"
 "path/filepath"
 "strings"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "github.com/jackc/pgx/v5"
)

// Only each publisher's own root is ever scanned or mutated. Retain the
// open directory cursor between bounded passes; never enumerate retired
// history, create another queue, or require the other publisher's file.
type relationalProofGC struct{directory *os.File}
type relationalProofGCProgress struct{Examined,Removed,Deferred int}
func(g *relationalProofGC)close(){if g.directory!=nil{_ = g.directory.Close();g.directory=nil}}

func(g *relationalProofGC)pass(ctx context.Context,conn *pgx.Conn,o LiveOptions,opts relationalDispatchOptions,limit int)(relationalProofGCProgress,error){
 var p relationalProofGCProgress
 if ctx==nil||conn==nil||limit<1||limit>10000||!o.validRoster(){return p,errors.New("invalid proof cleanup pass")}
 root,suffix:=opts.BRoot,sensoringest.CorrelationVerificationSuffix
 switch o.Side{case "b":case "c":root,suffix=opts.CRoot,sensoringest.CorrelationCompletionSuffix;default:return p,errors.New("proof cleanup requires publisher identity")}
 if e:=sensoringest.CheckCorrelationPublicationRoots(opts.ReadyRoot,opts.BRoot,opts.CRoot,opts.Contract);e!=nil{return p,e}
 if g.directory==nil{f,e:=os.Open(root);if e!=nil{return p,e};g.directory=f}
 entries,e:=g.directory.ReadDir(limit)
 if e!=nil&&!errors.Is(e,io.EOF){g.close();return p,e}
 if errors.Is(e,io.EOF){g.close()}
 // Always sync the owner directory if any unlink succeeded, even if a
 // later file in this page fails validation.
 for _,entry:=range entries{
  if e=ctx.Err();e!=nil{g.close();break}
  p.Examined++
  if !strings.HasSuffix(entry.Name(),suffix){continue}
  key:=strings.TrimSuffix(entry.Name(),suffix)
  if !localDigest(key)||!entry.Type().IsRegular(){e=errors.New("invalid retained proof filename or type");g.close();break}
  var removed bool
  removed,e=removeRetiredOwnerProof(ctx,conn,o,opts,key,root,suffix)
  if e!=nil{g.close();break}
  if removed{p.Removed++}else{p.Deferred++}
 }
 if p.Removed>0{if x:=liveSyncDir(root);x!=nil{return p,errors.Join(e,x)}}
 if errors.Is(e,io.EOF){e=nil}
 return p,e
}

func removeRetiredOwnerProof(ctx context.Context,conn *pgx.Conn,o LiveOptions,opts relationalDispatchOptions,key,root,suffix string)(bool,error){
 meta,final,done,e:=sensoringest.ReadCorrelationRetired(opts.ReadyRoot,key,opts.Contract)
 if e!=nil||!done{return false,e}
 sensor,ok:=o.sensorFor(meta.SensorID);if !ok{return false,errors.New("proof cleanup sensor not registered")}
 bproof,e:=sensoringest.VerificationProof(meta);if e!=nil{return false,e}
 batch:=sensorsor.ID("receiver-live-batch-v1",sensor.SensorUUID,string(meta.Stream),meta.BatchID)
 pin:=strings.TrimSuffix(string(bproof),"\n")
 // A reclamation's exact locked SQL transaction compared the same
 // B and C proofs before setting reclaimed_at. B requires only its
 // existing read-only A/metadata access; no grant on C is necessary.
 var reclaimed bool
 e=conn.QueryRow(ctx,`SELECT a.reclaimed_at IS NOT NULL
 FROM pathfinder_a_stage.batch_completion a JOIN pathfinder.sensor_batch b USING(batch_id)
 WHERE a.batch_id=$1::uuid AND a.receipt_proof=$2 AND a.source_records=$3
 AND b.sensor_id=$4::uuid AND b.stream=$5 AND b.schema_version=$6 AND b.wire_batch_id=$7
 AND b.payload_sha256=$8 AND b.payload_bytes=$9 AND b.record_count=a.source_records
 AND b.preserved_at=$10 AND b.custody_reference=$11`,
 batch,pin,int64(meta.RecordCount),sensor.SensorUUID,string(meta.Stream),meta.SchemaVersion,meta.BatchID,meta.SHA256,int64(meta.PayloadBytes),localPGTime(meta.PreservedAt),receiverBatchReference(key)).Scan(&reclaimed)
 if e!=nil||!reclaimed{return false,e}
 switch o.Side{
 case "b":
  if _,e=sensoringest.ReadCorrelationVerificationProof(root,key,meta);e!=nil{return false,e}
 case "c":
  var local sensoringest.CorrelationCompletion
  local,e=sensoringest.ReadCorrelationCompletion(root,key,meta,opts.Contract);if e!=nil{return false,e}
  if local!=final{return false,errors.New("C proof differs from receiver retirement")}
 default:return false,errors.New("invalid proof cleanup role")
 }
 if e=ctx.Err();e!=nil{return false,e}
 if e=os.Remove(filepath.Join(root,key+suffix));e!=nil{return false,e}
 return true,nil
}
