// Package acquisition connects admission, source transport and durable custody.
package acquisition

import (
 "context"
 "crypto/rand"
 "errors"
 "io"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/budget"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/custody"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/source"
)

// Attempt identifies one retrieval. The journal must persist it before any
// network request, bind the exact effective collection policy, and reconcile
// uncertain outcomes by ID rather than issuing another request blindly.
type Attempt struct {
 ID [16]byte
 Collection source.Collection
 StartedAt time.Time
}
type Outcome struct {
 CompletedAt time.Time
 Artifact *custody.Receipt
 FailureClass string
}
// Journal is a durable database boundary, not an in-memory queue. Finish must
// atomically register the artifact, retrieval, processing job and next due time
// on success; it must also persist failures and retry times. Both operations
// require idempotent read-back proof for the exact attempt ID.
type Journal interface {
 Begin(context.Context, Attempt) error
 Finish(context.Context, Attempt, Outcome) error
}
type Result struct {
 AttemptID [16]byte
 State string
 Artifact *custody.Receipt
 ReceiptCleanupPending bool
}
type Runner struct {
 Budget *budget.Budget
 Store custody.Store
 Journal Journal
 Receipts ReceiptStore
 Approve source.Approval
 OperationTimeout, JournalTimeout time.Duration
 StoredLimit, OverheadBytes int64
}
const (
 NotAdmitted = "NOT_ADMITTED"
 Registered = "REGISTERED"
 Failed = "FAILED"
 Unresolved = "UNRESOLVED"
)
type fetchFunc func(context.Context, source.Collection, source.Adapter, source.Approval, io.Writer)(source.Receipt,error)

func(r Runner) Run(ctx context.Context,c source.Collection,a source.Adapter)(Result,error){
 return r.run(ctx,c,a,source.Acquire)
}
func(r Runner) run(ctx context.Context,c source.Collection,a source.Adapter,fetch fetchFunc)(res Result,err error){
 res.State=NotAdmitted
 if r.Budget==nil||r.Journal==nil||r.Receipts.Dir==""||r.Approve==nil||r.OperationTimeout<=0||r.JournalTimeout<=0||r.StoredLimit<1||r.StoredLimit>2<<30||r.OverheadBytes<1||!c.Enabled||c.CredentialRef!="" {return res,errors.New("invalid or unsupported acquisition configuration")}
 if err=source.Validate([]source.Collection{c},[]source.Adapter{a});err!=nil{return res,err}
 if err=ctx.Err();err!=nil{return res,err}
 if _,err=rand.Read(res.AttemptID[:]);err!=nil{return res,err}
 lease,err:=r.Budget.Reserve(time.Now(),budget.Request{RawBytes:c.MaxBytes,CompressedBytes:r.StoredLimit,OverheadBytes:r.OverheadBytes});if err!=nil{return res,err}
 defer func(){if e:=r.Budget.Settle(lease);e!=nil{res.State=Unresolved;err=errors.Join(err,e)}}()
 attempt:=Attempt{res.AttemptID,c,time.Now().UTC()}
 jctx,cancel:=context.WithTimeout(ctx,r.JournalTimeout)
 err=r.Journal.Begin(jctx,attempt);cancel()
 if err!=nil{res.State=Unresolved;return res,errors.New("begin outcome unresolved; reconcile attempt ID")}
 opctx,stop:=context.WithTimeout(ctx,r.OperationTimeout)
 artifact,fetchErr:=r.Store.Preserve(opctx,c.MaxBytes,r.StoredLimit,func(w io.Writer)(int64,[32]byte,error){v,e:=fetch(opctx,c,a,r.Approve,w);return v.Bytes,v.SHA256,e})
 stop()
 outcome:=Outcome{CompletedAt:time.Now().UTC()}
 if fetchErr==nil{outcome.Artifact=&artifact;res.Artifact=&artifact}else{outcome.FailureClass="ACQUISITION_OR_CUSTODY_FAILED"}
 if err=r.Receipts.Save(TerminalReceipt{attempt,outcome});err!=nil{res.State=Unresolved;return res,errors.New("terminal receipt persistence unresolved; reconcile attempt ID")}
 // A cancelled acquisition still needs a bounded terminal journal attempt.
 jctx,cancel=context.WithTimeout(context.WithoutCancel(ctx),r.JournalTimeout)
 err=r.Journal.Finish(jctx,attempt,outcome);cancel()
 if err!=nil{res.State=Unresolved;return res,errors.New("finish outcome unresolved; reconcile attempt ID")}
 if e:=r.Receipts.retire(TerminalReceipt{attempt,outcome});e!=nil{res.ReceiptCleanupPending=true}
 if fetchErr!=nil{res.State=Failed;return res,errors.New(outcome.FailureClass)}
 res.State=Registered;return res,nil
}
