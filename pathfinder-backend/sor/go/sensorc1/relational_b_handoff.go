package sensorc1
import(
 "context"
 "errors"
 "os"
 "strings"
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
 r,e:=v.verify(ctx,dir,key,sensor,maxRecords,maxBytes);if e!=nil{return e}
 return publishStageB(ctx,dir,root,key,r)
}
func verifyAndPublishStageWireless[T w.Facts](ctx context.Context,v *relationalBStage,dir,root,key string,sensor LiveSensor,maxRecords int)error{
 r,e:=verifyRelationalBWireless[T](ctx,v,dir,key,sensor,maxRecords);if e!=nil{return e}
 return publishStageB(ctx,dir,root,key,r)
}
