package sensorc1
import(
 "context"
 "errors"
 "os"
 "strings"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "github.com/jackc/pgx/v5"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
)
func publishStageB(ctx context.Context,dir,root,key string,r sensoringest.ReadyReceipt)error{
 if e:=sensoringest.CheckVerificationRoot(root);e!=nil{return e}
 if root==dir||strings.HasPrefix(root,dir+"/")||strings.HasPrefix(dir,root+"/"){return errors.New("B requires separate proof root")}
 a,e:=os.Stat(dir);if e!=nil{return e};b,e:=os.Stat(root);if e!=nil{return e}
 if os.SameFile(a,b){return errors.New("B proof root aliases custody")}
 current,e:=sensoringest.ReadReadyReceipt(dir,key);if e!=nil{return e}
 if current!=r{return errors.New("B receipt changed after verification")}
 if e=ctx.Err();e!=nil{return e}
 return sensoringest.PublishCorrelationVerificationProof(root,key,r)
}
func(v *relationalBStage)verifyAndPublish(ctx context.Context,dir,root,key string,sensor LiveSensor,maxRecords,maxBytes int)error{
 if done,e:=v.reclaimedProof(ctx,dir,root,key,sensor);e!=nil||done{return e}
 r,e:=v.verify(ctx,dir,key,sensor,maxRecords,maxBytes);if e!=nil{return e}
 return publishStageB(ctx,dir,root,key,r)
}
func verifyAndPublishStageWireless[T w.Facts](ctx context.Context,v *relationalBStage,dir,root,key string,sensor LiveSensor,maxRecords int)error{
 if done,e:=v.reclaimedProof(ctx,dir,root,key,sensor);e!=nil||done{return e}
 r,e:=verifyRelationalBWireless[T](ctx,v,dir,key,sensor,maxRecords);if e!=nil{return e}
 return publishStageB(ctx,dir,root,key,r)
}

// Reclaimed rows cannot be independently read again. Recognize only an
// existing exact B-owned proof plus the matching durable reclamation pin.
// Never recreate a missing proof or authorize a new original from this path.
func(v *relationalBStage)reclaimedProof(ctx context.Context,dir,root,key string,sensor LiveSensor)(bool,error){
 if ctx==nil||v==nil||v.conn==nil{return false,errors.New("missing B worker")}
 meta,e:=readReclaimReceipt(dir,key);if e!=nil{return false,e}
 if meta.SensorID!=sensor.SensorID||!safeID.MatchString(sensor.SensorID)||!uuidPattern.MatchString(sensor.SensorUUID){return false,errors.New("B replay identity mismatch")}
 batch:=sensorsor.ID("receiver-live-batch-v1",sensor.SensorUUID,string(meta.Stream),meta.BatchID)
 proof,e:=sensoringest.VerificationProof(meta);if e!=nil{return false,e}
 var reclaimed bool
 e=v.conn.QueryRow(ctx,"SELECT reclaimed_at IS NOT NULL FROM pathfinder_a_stage.batch_completion WHERE batch_id=$1::uuid AND receipt_proof=$2 AND source_records=$3",batch,strings.TrimSuffix(string(proof),"\n"),meta.RecordCount).Scan(&reclaimed)
 if errors.Is(e,pgx.ErrNoRows){return false,nil};if e!=nil||!reclaimed{return false,e}
 if _,e=sensoringest.ReadCorrelationVerificationProof(root,key,meta);e!=nil{return false,e}
 return true,nil
}
