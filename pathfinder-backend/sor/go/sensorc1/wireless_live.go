package sensorc1

import(
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
)

// Direct proof publication for the older scan contract. Retained stages
// publish correlation-specific B/C proofs independently; their runtime
// explicitly rejects a nonempty VerificationRoot.
func publishLiveProof(o LiveOptions,key string,r sensoringest.ReadyReceipt)error{
 if bulk.IsWirelessStream(string(r.Stream)){
  if !o.WirelessAdmission||o.Side!="b"{return sensoringest.ErrUnsupported}
  return sensoringest.PublishWirelessCandidateVerificationProof(o.VerificationRoot,key,r)
 }
 return sensoringest.PublishVerificationProof(o.VerificationRoot,key,r)
}
