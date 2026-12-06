package pgjournal

import (
 "context"
 "errors"

)

// Accept publishes a complete sealed job in one transaction. The caller
// selects bounded job-wide limits, distinct from batch framing limits. An
// uncertain acknowledgement is reconciled by replaying the same job ID.
func(s StageSink)Accept(ctx context.Context,maxRecords int,maxPayloadBytes int64)error{
 if s.DB==nil||s.Job.JobID<1||maxRecords<1||maxRecords>1000000||maxPayloadBytes<1||maxPayloadBytes>1<<30{return errors.New("invalid publication request")}
 var ok bool
 e:=s.DB.QueryRowContext(ctx,"SELECT optic_runtime.accept_processing_job($1,$2,$3)",s.Job.JobID,maxRecords,maxPayloadBytes).Scan(&ok)
 if e!=nil{return e};if !ok{return errors.New("publication acknowledgement unresolved")};return nil
}
