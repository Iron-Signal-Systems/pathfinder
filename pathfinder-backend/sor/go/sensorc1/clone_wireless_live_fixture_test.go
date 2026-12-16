// Direct wireless A/B dispatch used only by isolated SQL fixtures.
package sensorc1

import(
 "context"
 "errors"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
 "github.com/jackc/pgx/v5"
)
func processWirelessA(ctx context.Context,c *pgx.Conn,dir,key string,s LiveSensor,r sensoringest.ReadyReceipt)(bool,error){
 var e error
 switch string(r.Stream){
 case "wifi":_,e=commitWirelessOriginalCandidate[w.WiFiFacts](ctx,c,dir,key,s,4096)
 case "bluetooth_classic":_,e=commitWirelessOriginalCandidate[w.ClassicFacts](ctx,c,dir,key,s,4096)
 case "bluetooth_le":_,e=commitWirelessOriginalCandidate[w.LEFacts](ctx,c,dir,key,s,4096)
 default:return false,sensoringest.ErrUnsupported
 }
 return e==nil,e
}
func processWirelessB(ctx context.Context,c *pgx.Conn,dir,key string,s LiveSensor,r sensoringest.ReadyReceipt)(bool,error){
 var e error
 switch string(r.Stream){
 case "wifi":_,e=verifyWirelessOriginalCandidate[w.WiFiFacts](ctx,c,dir,key,s,4096)
 case "bluetooth_classic":_,e=verifyWirelessOriginalCandidate[w.ClassicFacts](ctx,c,dir,key,s,4096)
 case "bluetooth_le":_,e=verifyWirelessOriginalCandidate[w.LEFacts](ctx,c,dir,key,s,4096)
 default:return false,sensoringest.ErrUnsupported
 }
 if errors.Is(e,errLiveOriginalNotCommitted){return false,nil}
 return e==nil,e
}
