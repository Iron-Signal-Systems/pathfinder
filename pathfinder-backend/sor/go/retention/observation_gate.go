package retention

import (
 "context"
 "fmt"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "github.com/jackc/pgx/v5"
)

// All observation DDL acquires the same gate before floor or relation
// locks. Waiting maintenance therefore cannot hold a floor lock needed
// by an in-flight A worker. The caller's bounded context remains the
// hard limit, and transaction rollback releases all acquired locks.
func lockObservationMaintenance(ctx context.Context,tx pgx.Tx)error{
 if _,e:=tx.Exec(ctx,"SET LOCAL lock_timeout='35s'");e!=nil{return e}
 if _,e:=tx.Exec(ctx,"SELECT pg_advisory_xact_lock($1)",sensorsor.ObservationMaintenanceLock);e!=nil{return fmt.Errorf("drain observation workers: %w",e)}
 _,e:=tx.Exec(ctx,"SET LOCAL lock_timeout='10s'")
 return e
}
