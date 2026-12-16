// Isolated direct-table SQL regression fixture; not part of retained services.
package sensorc1

import(
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "path/filepath"
 "strings"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
 "github.com/jackc/pgx/v5"
)

// This private development checkpoint cannot be consumed by the live
// receiver reaper or live B discovery. No .verified or .done files.
// The checkpoint binds the exact receipt, registered sensor and database
// identity. Its existence never substitutes for a fresh candidate B
// verification (no retention coordination has been enabled).
const wirelessCandidateSuffix=".wireless-candidate-b"

func wirelessCheckpointBody(dbOID,systemID string,sensor LiveSensor,r sensoringest.ReadyReceipt)([]byte,error){
 if dbOID==""||systemID==""||sensor.SensorID!=r.SensorID||!uuidPattern.MatchString(sensor.SensorUUID){return nil,errors.New("C1 wireless: invalid checkpoint authority")}
 raw,e:=json.Marshal(struct{
  Format,DatabaseOID,SystemID,SensorUUID string
  Receipt sensoringest.ReadyReceipt
 }{"pathfinder-wireless-candidate-b-v1",dbOID,systemID,sensor.SensorUUID,r})
 if e!=nil{return nil,e}
 d:=sha256.Sum256(raw)
 return []byte(hex.EncodeToString(d[:])+"\n"),nil
}
func verifyAndCheckpointWirelessCandidate[T w.Facts](ctx context.Context,conn *pgx.Conn,directory,key,state string,sensor LiveSensor,maxRecords int)error{
 if ctx==nil||conn==nil{return errors.New("C1 wireless: missing checkpoint context")}
 if e:=liveDirectory(state,0700);e!=nil{return e}
 // No state files in, above, or below the receiver custody tree.
 if state==directory||strings.HasPrefix(state,directory+"/")||strings.HasPrefix(directory,state+"/"){return errors.New("C1 wireless: independent private state required")}
 var db,oid,systemID string
 if e:=conn.QueryRow(ctx,"SELECT current_database(),(SELECT oid::text FROM pg_database WHERE datname=current_database()),system_identifier::text FROM pg_control_system()").Scan(&db,&oid,&systemID);e!=nil{return e}
 if db!="pathfinder_c1_clone"{return errors.New("C1 wireless: candidate database required")}
 r,e:=verifyWirelessOriginalCandidate[T](ctx,conn,directory,key,sensor,maxRecords);if e!=nil{return e}
 expected,e:=sensoringest.ReadyKey(r.SensorID,r.Stream,r.BatchID);if e!=nil||key!=expected{return errors.New("C1 wireless: checkpoint key mismatch")}
 current,e:=sensoringest.ReadReadyReceipt(directory,key);if e!=nil{return e}
 if current!=r{return errors.New("C1 wireless: custody receipt changed after B")}
 body,e:=wirelessCheckpointBody(oid,systemID,sensor,r);if e!=nil{return e}
 if e=ctx.Err();e!=nil{return e}
 // Reuse existing fsync, no-replacement link and directory barrier.
 // A conflicting checkpoint is an error, not a reason to overwrite.
 return livePublish(filepath.Join(state,key+wirelessCandidateSuffix),body)
}

// Verify and publish only after full independent reconstruction succeeds.
// The isolated receiver's proof consumer is separately provisioned.
// Expiration requires a completed retirement plus correlation coverage;
// the ordinary receiver remains unable to retire wireless custody.
func verifyAndAuthorizeWirelessCandidate[T w.Facts](ctx context.Context,conn *pgx.Conn,directory,key,state,proofRoot string,sensor LiveSensor,maxRecords int)error{
 if proofRoot==state||proofRoot==directory||strings.HasPrefix(proofRoot,directory+"/")||strings.HasPrefix(directory,proofRoot+"/"){return errors.New("C1 wireless: separate B proof root required")}
 if e:=sensoringest.CheckWirelessCandidateRoot(directory);e!=nil{return e}
 if e:=sensoringest.CheckVerificationRoot(proofRoot);e!=nil{return e}
 // Pin receipt before verification; verifyAndCheckpoint independently
 // checks it during and after traversal. No A rows are reused.
 r,e:=sensoringest.ReadReadyReceipt(directory,key);if e!=nil{return e}
 if e=verifyAndCheckpointWirelessCandidate[T](ctx,conn,directory,key,state,sensor,maxRecords);e!=nil{return e}
 current,e:=sensoringest.ReadReadyReceipt(directory,key);if e!=nil{return e}
 if r!=current{return errors.New("C1 wireless: custody changed")}
 if e=ctx.Err();e!=nil{return e}
 return sensoringest.PublishWirelessCandidateVerificationProof(proofRoot,key,r)
}
