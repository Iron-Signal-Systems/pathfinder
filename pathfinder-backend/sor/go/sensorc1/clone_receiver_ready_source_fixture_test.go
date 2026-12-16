// Finite roster-based READY projection helpers for remaining isolated SQL tests only.
package sensorc1

// This fixture constructs the one direct V6 PostgreSQL regression plan.
// Receiver READY custody remains the authority for the original timestamp;
// the synthetic roster describes only the fixture identity.
import (
    "errors"
    "path/filepath"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
)

// These descriptors belong only to the isolated direct SQL fixture.
// They do not contain scheduler state or carry completion authority.
type localReadyBatch struct{
    LocalFrozenBatch
    start int64
}
type localReadySegment struct{
    LocalFrozenSegment
    stream sensoringest.Stream
    id,version,receiverDir string
}
type receiverReadyOriginal struct{
    segment *localReadySegment
    batch localReadyBatch
    key string
}
func receiverSegmentReference(s *localReadySegment)string{
    return "receiver-archive:"+s.SHA256+"/"+filepath.Base(s.RelativePath)
}
func checkReceiverReceipt(r LocalFrozenRoster,s *localReadySegment,b localReadyBatch,p sensoringest.ReadyReceipt)error{
    if p.SensorID!=r.SensorID||p.Stream!=s.stream||p.BatchID!=b.WireID||p.SchemaVersion!=s.version||p.SHA256!=b.SHA256||p.RecordCount!=b.Records||p.PayloadBytes!=b.Bytes{
        return errors.New("C1 receiver READY: receipt differs from pinned original")
    }
    return nil
}
func prepareReceiverReady(r LocalFrozenRoster,j receiverReadyOriginal)(sensorsor.BatchSQL,error){
    var zero sensorsor.BatchSQL
    p,body,err:=sensoringest.ReadReady(j.segment.receiverDir,j.key);if err!=nil{return zero,err}
    if err=checkReceiverReceipt(r,j.segment,j.batch,p);err!=nil{return zero,err}
    s,b:=j.segment,j.batch
    prepared,err:=prepareWithVerifiedDigest(Input{SensorID:r.SensorID,SensorUUID:r.SensorUUID,Stream:s.stream,SchemaVersion:p.SchemaVersion,WireBatchID:b.WireID,BatchUUID:b.UUID,SegmentOrdinalStart:b.start,Payload:body},true,p.SHA256)
    if err!=nil{return zero,err}
    if prepared.Evidence.Count!=p.RecordCount{return zero,errors.New("C1 receiver READY: projection count mismatch")}
    plan:=sensorsor.BatchSQL{SensorUUID:r.SensorUUID,SegmentUUID:s.id,BatchUUID:b.UUID,Stream:string(s.stream),WireBatchID:b.WireID,SchemaVersion:p.SchemaVersion,SegmentFilename:filepath.Base(s.RelativePath),SegmentSHA:s.SHA256,SegmentReference:receiverSegmentReference(s),SegmentBytes:s.StoredBytes,SegmentRecords:s.Records,SHA:p.SHA256,Reference:receiverBatchReference(j.key),Bytes:p.PayloadBytes,PreservedAt:p.PreservedAt,Evidence:prepared.Evidence}
    if err=plan.Validate();err!=nil{return zero,err}
    return plan,nil
}
