package sensorc1

import (
 "context"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
)

// OriginalSourceReader independently reopens immutable original evidence.
// A prepared projection is not authority to accept or delete that evidence.
type OriginalSourceReader interface {
    OpenOriginal(context.Context,Prepared)(OriginalBatch,error)
}

// SoRSQLExecutor is an in-jail PostgreSQL SQL owner. Implementations must
// enforce exact sensor, stream, batch ID, hash, bytes, record count, child
// coverage and receipt provenance against committed SQL, not only marker
// existence. Production implementations must use only local PostgreSQL.
type SoRSQLExecutor interface {
    Inspect(context.Context,sensorsor.BatchSQL)(SQLBatchState,error)
    Execute(context.Context,[]byte)error
    Verify(context.Context,sensorsor.BatchSQL)error
}
