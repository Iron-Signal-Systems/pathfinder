// Package pgjournal implements the acquisition journal through the dedicated
// OPTIC PostgreSQL functions. A driver and connection lifecycle are supplied
// by the runtime; this package never opens a connection to the observation SoR.
package pgjournal

import (
 "context"
 "crypto/sha256"
 "database/sql"
 "encoding/json"
 "errors"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/acquisition"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/source"
)

type Journal struct { DB *sql.DB }
var _ acquisition.Journal = Journal{}

// ConfigDigest is the v1 exact collection serialization profile. The
// configuration authority must use the same function when sealing approval.
// Changing field definitions or serialization requires a new approval profile.
func ConfigDigest(c source.Collection)([32]byte,error){
 data,err:=json.Marshal(c);if err!=nil{return [32]byte{},err};return sha256.Sum256(data),nil
}
func timestamp(t time.Time)time.Time{return t.UTC().Truncate(time.Microsecond)}
func(j Journal) Begin(ctx context.Context,a acquisition.Attempt)error{
 if j.DB==nil||a.ID==[16]byte{}||a.StartedAt.IsZero(){return errors.New("invalid acquisition attempt")}
 c:=a.Collection;digest,err:=ConfigDigest(c);if err!=nil{return err}
 var fresh bool
 err=j.DB.QueryRowContext(ctx,"SELECT optic_runtime.begin_acquisition($1,$2,$3,$4,$5,$6,$7,$8,$9)",a.ID[:],c.Provider,c.Key,c.Adapter,c.PolicyRef,digest[:],timestamp(a.StartedAt),c.ScheduleSeconds,c.RetrySeconds).Scan(&fresh)
 if err!=nil{return err}
 if !fresh{return errors.New("acquisition not newly admitted; reconcile before retry")}
 return nil
}
func(j Journal) Approve(ctx context.Context,c source.Collection)error{
 if j.DB==nil||!c.Enabled||c.CommercialUse!=source.Allowed{return errors.New("acquisition approval unavailable")}
 digest,err:=ConfigDigest(c);if err!=nil{return err}
 var ok bool
 err=j.DB.QueryRowContext(ctx,"SELECT optic_runtime.approve_acquisition($1,$2,$3,$4,$5)",c.Provider,c.Key,c.Adapter,c.PolicyRef,digest[:]).Scan(&ok)
 if err!=nil{return err};if !ok{return errors.New("acquisition policy not approved")};return nil
}
func(j Journal) Finish(ctx context.Context,a acquisition.Attempt,o acquisition.Outcome)error{
 if j.DB==nil||a.ID==[16]byte{}||a.StartedAt.IsZero()||o.CompletedAt.IsZero()||o.CompletedAt.Before(a.StartedAt)||(o.Artifact==nil)==(o.FailureClass==""){return errors.New("invalid acquisition outcome")}
 digest,err:=ConfigDigest(a.Collection);if err!=nil{return err}
 var hash,original,stored,failure any
 if o.Artifact!=nil{hash=o.Artifact.SHA256[:];original=o.Artifact.OriginalBytes;stored=o.Artifact.StoredBytes}else{failure=o.FailureClass}
 var ok bool
 err=j.DB.QueryRowContext(ctx,"SELECT optic_runtime.finish_acquisition($1,$2,$3,$4,$5,$6,$7,$8)",a.ID[:],digest[:],timestamp(a.StartedAt),timestamp(o.CompletedAt),hash,original,stored,failure).Scan(&ok)
 if err!=nil{return err};if !ok{return errors.New("acquisition registration not proven")};return nil
}

type State struct {
 Outcome string
 CollectionID, RetrievalID sql.NullInt64
 NextDue sql.NullTime
}
// Lookup proves the committed state visible to this transaction. An ABSENT
// result is not permission to retry a possibly in-flight transaction.
func(j Journal)Lookup(ctx context.Context,id [16]byte)(State,error){
 var s State
 if j.DB==nil||id==[16]byte{}{return s,errors.New("invalid recovery lookup")}
 err:=j.DB.QueryRowContext(ctx,"SELECT state, collection_id, retrieval_id, next_due_at FROM optic_runtime.acquisition_state($1)",id[:]).Scan(&s.Outcome,&s.CollectionID,&s.RetrievalID,&s.NextDue)
 if err!=nil{return State{},err}
 switch s.Outcome{case "ABSENT","ACTIVE","REGISTERED","FAILED","INCONSISTENT":return s,nil;default:return State{},errors.New("unknown acquisition state")}
}

var _ acquisition.RecoveryJournal = Journal{}

// Schedule restores the exact current approved collection's due time and active
// slot. No row is an error; disabled or changed configurations do not dispatch.
func(j Journal)Schedule(ctx context.Context,c source.Collection)(acquisition.ScheduleState,error){
 var s acquisition.ScheduleState
 if j.DB==nil||!c.Enabled{return s,errors.New("schedule unavailable")}
 digest,err:=ConfigDigest(c);if err!=nil{return s,err}
 var active []byte
 err=j.DB.QueryRowContext(ctx,"SELECT next_due_at,active_attempt_id FROM optic_runtime.acquisition_schedule_state($1,$2,$3,$4,$5)",c.Provider,c.Key,c.Adapter,c.PolicyRef,digest[:]).Scan(&s.NextDue,&active)
 if err!=nil{return acquisition.ScheduleState{},err}
 if s.NextDue.IsZero()||(active!=nil&&len(active)!=16){return acquisition.ScheduleState{},errors.New("invalid durable schedule")}
 if active!=nil{copy(s.ActiveID[:],active);if s.ActiveID==[16]byte{}{return acquisition.ScheduleState{},errors.New("invalid active attempt")}}
 return s,nil
}
