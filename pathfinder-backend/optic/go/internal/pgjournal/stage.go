// PostgreSQL stage sink. It cannot publish intelligence.
package pgjournal

import(
 "context"
 "database/sql"
 "errors"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/processing"
)
type StageSink struct{DB *sql.DB;Job processing.Job}
var _ processing.Sink=StageSink{}
func(s StageSink)Stage(ctx context.Context,b processing.Batch)error{
 if s.DB==nil||s.Job.JobID<1||s.Job!=b.Job{return errors.New("staging job identity mismatch")}
 data,e:=processing.EncodeBatch(b);if e!=nil{return e}
 var ok bool
 e=s.DB.QueryRowContext(ctx,"SELECT optic_runtime.stage_processing_batch($1,$2,$3,$4)",b.Job.JobID,b.Ordinal,data,b.SHA256[:]).Scan(&ok)
 if e!=nil{return e};if !ok{return errors.New("stage commit not proven")};return nil
}
func(s StageSink)Seal(ctx context.Context,p processing.Proof)error{
 if s.DB==nil||s.Job.JobID<1||s.Job!=p.Job||p.Batches<0||p.Records<0||p.Claims<0||p.MetadataRecords<0||p.Claims>p.Records||p.MetadataRecords!=p.Records-p.Claims||p.Bytes!=s.Job.OriginalBytes||p.StreamSHA256!=s.Job.ArtifactSHA256{return errors.New("invalid staging proof")}
 var ok bool
 e:=s.DB.QueryRowContext(ctx,"SELECT optic_runtime.seal_processing_stage($1,$2,$3,$4,$5,$6,$7)",p.Job.JobID,p.Batches,p.Records,p.Claims,p.MetadataRecords,p.Bytes,p.StreamSHA256[:]).Scan(&ok)
 if e!=nil{return e};if !ok{return errors.New("stage seal commit not proven")};return nil
}
