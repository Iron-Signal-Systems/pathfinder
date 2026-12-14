package main

import(
 "errors"
 "encoding/hex"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
)
const correlationReceiverAuthorization="I_VERIFIED_AN_ISOLATED_PATHFINDER_RETAINED_RECEIVER"
func validateCorrelationMode(enabled,sor,v6,v7,wireless bool,bulk int64,ready,broot,croot,contract,auth,archive,proof,catalog string)error{
 if !enabled{
  if croot!=""||contract!=""||auth!=""{return errors.New("retained receiver options require explicit B+C mode")}
  return nil
 }
 raw,e:=hex.DecodeString(contract)
 if sor||v6||!v7||!wireless||bulk<=0||ready==""||broot==""||croot==""||e!=nil||len(raw)!=32||hex.EncodeToString(raw)!=contract||auth!=correlationReceiverAuthorization||archive!=""||proof!=""||catalog!=""{return errors.New("isolated B+C mode requires V7/wireless bulk (no V6 admission), distinct roots, exact contract and no legacy retirement")}
 return sensoringest.CheckCorrelationPublicationRoots(ready,broot,croot,contract)
}
