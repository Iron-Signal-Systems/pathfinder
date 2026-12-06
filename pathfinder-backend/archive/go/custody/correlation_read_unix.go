//go:build freebsd || linux

package custody

import (
 "context"
 "encoding/json"
 "io"
 "os"
 "path/filepath"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/archivecodec"
)

// CorrelationCandidate is the exact pin set from the restricted catalog view.
// A catalog row is not itself B acceptance.
type CorrelationCandidate struct {
 DiscoveryID int64 `json:"discovery_id"`
 Key string `json:"original_key"`
 SensorID string `json:"sensor_id"`
 Stream sensoringest.Stream `json:"stream"`
 BatchID string `json:"wire_batch_id"`
 SchemaVersion string `json:"schema_version"`
 OriginalSHA256 string `json:"original_sha256"`
 OriginalBytes int64 `json:"original_bytes"`
 Records int64 `json:"record_count"`
 ReceiptSHA256 string `json:"receipt_sha256"`
 ManifestSHA256 string `json:"manifest_sha256"`
 EncodedSHA256 string `json:"encoded_sha256"`
 EncodedBytes int64 `json:"encoded_bytes"`
 MembershipSHA256 string `json:"membership_sha256"`
 Locator string `json:"archive_locator"`
 CompletionSHA256 string `json:"completion_sha256"`
 ProofSHA256 string `json:"proof_sha256"`
}

func (p CorrelationCandidate) valid() bool {
 for _,h:=range []string{p.Key,p.OriginalSHA256,p.ReceiptSHA256,p.ManifestSHA256,p.EncodedSHA256,p.MembershipSHA256,p.CompletionSHA256,p.ProofSHA256}{
  if !validKey(h){return false}
 }
 k,e:=sensoringest.ReadyKey(p.SensorID,p.Stream,p.BatchID)
 return e==nil&&k==p.Key&&p.DiscoveryID>0&&p.SchemaVersion!=""&&p.Records>0&&p.Records<=archivecodec.MaxRecords&&p.OriginalBytes>=p.Records&&p.OriginalBytes<=archivecodec.MaxRawBytes&&p.EncodedBytes>0&&p.EncodedBytes<=archivecodec.MaxEncodedBytes&&p.Locator==p.Key[:2]+"/"+p.Key+"/"+payloadName
}

// CorrelationReader has no writer lock, database access, or publication
// methods. The jail must mount both roots read-only.
type CorrelationReader struct { archive,ready,codec string }

func OpenCorrelationReader(archive,ready,codec string)(*CorrelationReader,error){
 if sameOrNested(archive,ready)||!filepath.IsAbs(codec)||filepath.Clean(codec)!=codec{return nil,ErrConflict}
 for _,root:=range []string{archive,ready,filepath.Join(ready,sensoringest.RetiredDirectory)}{
  if e:=canonicalDir(root,0750);e!=nil{return nil,e}
 }
 a,e:=os.Stat(archive);if e!=nil{return nil,e}
 b,e:=os.Stat(ready);if e!=nil{return nil,e}
 if os.SameFile(a,b){return nil,ErrConflict}
 return &CorrelationReader{archive:archive,ready:ready,codec:codec},nil
}

// Read verifies a completed receiver retirement and every catalog pin,
// then decompresses the original exactly once. Missing completion returns
// false,nil before opening COLD. The destination MUST be provisional;
// discard all output on any error and publish only after success.
// A completed original with missing cold files returns an error, not pending.
func(r *CorrelationReader)Read(ctx context.Context,p CorrelationCandidate,dst io.Writer)(bool,error){
 if r==nil||ctx==nil||dst==nil||!p.valid(){return false,ErrConflict}
 if e:=ctx.Err();e!=nil{return false,e}
 pins,complete,e:=sensoringest.ReadTieredCleanupPins(r.ready,p.Key)
 if e!=nil||!complete{return false,e}
 // ReadTieredCleanupPins already verifies B against the retired receipt,
 // exact authorization hash, completion marker and absence of READY names.
 // The temporary B/writer/verifier/ack files may have been reclaimed.
 if pins.Writer!=p.CompletionSHA256||pins.ArchiveProof!=p.ProofSHA256||pins.Membership!=p.MembershipSHA256{return false,ErrConflict}
 // The receiver pins the canonical catalog acknowledgment. Reconstruct
 // its identity, not its authority, from the already pinned candidate.
 ack:=struct{
  Format string `json:"format"`
  Key string `json:"key"`
  ManifestSHA256 string `json:"manifest_sha256"`
  ProofSHA256 string `json:"proof_sha256"`
  MembershipSHA256 string `json:"membership_sha256"`
 }{"pathfinder-archive-catalog-registered-v1",p.Key,p.ManifestSHA256,p.ProofSHA256,p.MembershipSHA256}
 ab,e:=json.Marshal(ack);if e!=nil{return false,e}
 if sha(ab)!=pins.CatalogAck{return false,ErrConflict}
 receipt,e:=sensoringest.ReadRetiredReceipt(r.ready,p.Key);if e!=nil{return false,e}
 h,e:=receiptDigest(receipt);if e!=nil{return false,e}
 if h!=p.ReceiptSHA256||receipt.SensorID!=p.SensorID||receipt.Stream!=p.Stream||receipt.BatchID!=p.BatchID||receipt.SchemaVersion!=p.SchemaVersion||receipt.SHA256!=p.OriginalSHA256||int64(receipt.PayloadBytes)!=p.OriginalBytes||int64(receipt.RecordCount)!=p.Records{return false,ErrConflict}
 dir:=filepath.Join(r.archive,p.Key[:2],p.Key)
 m,raw,e:=canonicalManifest(dir,p.Key);if e!=nil{return false,e}
 if sha(raw)!=p.ManifestSHA256||m.ReceiptSHA256!=p.ReceiptSHA256||m.EncodedSHA256!=p.EncodedSHA256||m.EncodedBytes!=p.EncodedBytes{return false,ErrConflict}
 f,e:=openImmutable(filepath.Join(dir,payloadName),p.EncodedBytes);if e!=nil{return false,e};defer f.Close()
 if e=archivecodec.Verify(ctx,r.codec,f,dst,rawProof(receipt),archivecodec.EncodedProof{Bytes:p.EncodedBytes,SHA256:p.EncodedSHA256});e!=nil{return false,e}
 if e=ctx.Err();e!=nil{return false,e}
 return true,nil
}
