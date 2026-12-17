package sensorc1
import(
 "context"
 "errors"
 "os"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/jackc/pgx/v5"
)
// Reclamation sessions carry the validated connection and slot ledger
// presence. Only the native generation controller schedules production work.
type relationalAReclaimer struct{conn *pgx.Conn;slotLedger bool}
func prepareRelationalAReclaimer(ctx context.Context,conn *pgx.Conn)(*relationalAReclaimer,error){
 if ctx==nil||conn==nil{return nil,errors.New("missing A reclaimer")}
 var safe bool
 if e:=conn.QueryRow(ctx,"SELECT current_database()='pathfinder_c1_clone' AND current_setting('synchronous_commit')='on'").Scan(&safe);e!=nil{return nil,e}
 if !safe{return nil,errors.New("isolated durable A reclamation required")}
 var slots bool
 if e:=conn.QueryRow(ctx,"SELECT to_regnamespace('pathfinder_slot_lab') IS NOT NULL").Scan(&slots);e!=nil{return nil,e}
 if slots{
  var readable bool
  if e:=conn.QueryRow(ctx,"SELECT has_table_privilege(current_user,'pathfinder_slot_lab.member','SELECT')").Scan(&readable);e!=nil||!readable{return nil,errors.New("slot ledger present but inaccessible to reclaimer")}
 }
 return &relationalAReclaimer{conn:conn,slotLedger:slots},nil
}
func readReclaimReceipt(dir,key string)(sensoringest.ReadyReceipt,error){
 r,e:=sensoringest.ReadReadyReceipt(dir,key)
 if errors.Is(e,os.ErrNotExist){r,e=sensoringest.ReadRetiredReceipt(dir,key)}
 if e==nil{e=validateRetainedObservationVersion(r)}
 return r,e
}
