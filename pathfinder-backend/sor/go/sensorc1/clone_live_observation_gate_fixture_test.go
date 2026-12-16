// Isolated direct-table SQL regression fixture; not part of retained services.
package sensorc1

import (
 "context"
 "errors"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "github.com/jackc/pgx/v5"
)

// A and B use the same gate, including V6 observation work on a V7
// backend. Check demand after obtaining the shared lock. Once a demand
// commits, no new observation job opens a data transaction until it is
// serviced. Other streams never acquire this lock. No source reads occur
// on the deferred path; READY remains the authoritative work queue.
func enterLiveObservationGate(ctx context.Context,conn *pgx.Conn)(func()error,error){
 var acquired bool
 if err:=conn.QueryRow(ctx,"SELECT pg_try_advisory_lock_shared($1)",sensorsor.ObservationMaintenanceLock).Scan(&acquired);err!=nil{return nil,err}
 if !acquired{return nil,errLiveControlPending}
 release:=func()error{
  c,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
  var unlocked bool
  err:=conn.QueryRow(c,"SELECT pg_advisory_unlock_shared($1)",sensorsor.ObservationMaintenanceLock).Scan(&unlocked)
  if err==nil&&!unlocked{err=errors.New("C1 live: observation maintenance lock lost")}
  if err!=nil{_ = conn.Close(c)}
  return err
 }
 var pending bool
 if err:=conn.QueryRow(ctx,"SELECT EXISTS(SELECT 1 FROM pathfinder.sensor_control_demand)").Scan(&pending);err!=nil{return nil,errors.Join(err,release())}
 if pending{
  if err:=release();err!=nil{return nil,err}
  return nil,errLiveControlPending
 }
 return release,nil
}
