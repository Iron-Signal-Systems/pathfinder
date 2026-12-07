package sensorsor

// ObservationMaintenanceLock is a database-local advisory lock, distinct
// from the original-batch locks. Live observation workers take shared
// session ownership before any catalog/data transaction. Maintenance
// takes exclusive transaction ownership before the existing floor lock.
const ObservationMaintenanceLock int64 = 0x50464f425344444c
