package sensorc1

import (
 "context"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
)

// SQLBatchState comes from PostgreSQL, never from a process-local flag.
type SQLBatchState string
const (
    SQLNew SQLBatchState="new"
    SQLComplete SQLBatchState="complete"
    SQLPartial SQLBatchState="partial"
    SQLConflict SQLBatchState="conflict"
)

// CloneDatabase and CloneWriteAuthorization guard isolated development
// database access. Retained runtime configuration uses the same constants
// to distinguish explicitly authorized disposable test targets.
const CloneDatabase = "pathfinder_c1_clone"
const CloneWriteAuthorization = "I_VERIFIED_AN_ISOLATED_PATHFINDER_C1_CLONE"

// PGRun is a bounded caller-supplied SQL command executor. A failed
// statement or unsuccessful process exit must return an error.
type PGRun func(context.Context, []byte) (string,error)

// SQLBatch is the established sensorsor.BatchSQL wire-agnostic SQL plan.
type SQLBatch = sensorsor.BatchSQL

// BVerificationProgress reports counts and elapsed time, not acceptance
// authority. The caller must independently establish durable completion.
type BVerificationProgress struct {
 Batches int64
 Records int64
 ExpectedRecords int64
 Elapsed time.Duration
}
