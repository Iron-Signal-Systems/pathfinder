package retention

import(
 "context"
 "errors"
 "fmt"
 "time"

 "github.com/jackc/pgx/v5"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
)

// Service the oldest requested control cohort per maintenance pass.
// The same stream-floor lock used for relocation and expiration excludes
// original writers until sparse partition DDL and membership commit.
// No payload is read and no producer is granted DDL authority.
func processControlDemand(ctx context.Context,conn *pgx.Conn,spaces map[string]Tier)(bool,error){
 tx,e:=conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.ReadCommitted});if e!=nil{return false,e}
 defer tx.Rollback(context.Background())
 var installed bool
 if e=tx.QueryRow(ctx,"SELECT to_regclass('pathfinder.sensor_control_demand') IS NOT NULL").Scan(&installed);e!=nil{return false,e}
 if !installed{return false,tx.Commit(ctx)}
 var pending bool
 if e=tx.QueryRow(ctx,"SELECT EXISTS(SELECT 1 FROM pathfinder.sensor_control_demand)").Scan(&pending);e!=nil{return false,e}
 if !pending{return false,tx.Commit(ctx)}
 for _,q:=range []string{"SET LOCAL timezone='UTC'","SET LOCAL datestyle='ISO, YMD'","SET LOCAL search_path=pg_catalog,pg_temp","SET LOCAL lock_timeout='2s'","SET LOCAL statement_timeout='60s'"}{if _,e=tx.Exec(ctx,q);e!=nil{return false,e}}
 // Pending demand prevents fresh A/B observation transactions. Give
 // existing workers time to finish, before taking any floor/DDL locks.
 if _,e=tx.Exec(ctx,"SET LOCAL lock_timeout='35s'");e!=nil{return false,e}
 if _,e=tx.Exec(ctx,"SELECT pg_advisory_xact_lock($1)",sensorsor.ObservationMaintenanceLock);e!=nil{return false,fmt.Errorf("drain observation workers: %w",e)}
 if _,e=tx.Exec(ctx,"SET LOCAL lock_timeout='10s'");e!=nil{return false,e}
 var locked string
 if e=tx.QueryRow(ctx,"SELECT stream FROM pathfinder.sensor_retention_floor WHERE stream='observations' FOR UPDATE").Scan(&locked);e!=nil{return false,e}
 var day time.Time
 var members []string
 var admitted bool
 e=tx.QueryRow(ctx,`SELECT q.cohort_day::timestamp AT TIME ZONE 'UTC',q.members,
 (q.cohort_day::timestamp AT TIME ZONE 'UTC')>=f.admitted_from
 FROM pathfinder.sensor_control_demand q CROSS JOIN pathfinder.sensor_retention_floor f
 WHERE f.stream='observations' ORDER BY q.cohort_day LIMIT 1 FOR UPDATE OF q`).Scan(&day,&members,&admitted)
 if errors.Is(e,pgx.ErrNoRows){return false,tx.Commit(ctx)}
 if e!=nil{return false,e}
 day=day.UTC()
 if admitted{
  inv,e:=inspectPlacement(ctx,tx,spaces,maxRetentionLeaves);if e!=nil{return false,e}
  var space string
  for _,g:=range inv.Candidates{
   if g.Family!="observations"||!g.Start.Equal(day)||!g.End.Equal(day.AddDate(0,0,1)){continue}
   if !g.PlacementOK{return false,errors.New("control demand base cohort placement invalid")}
   for k,t:=range spaces{if t==g.Tier{space=k}}
  }
  if space==""{return false,fmt.Errorf("control demand missing base UTC cohort %s",day.Format("2006-01-02"))}
  if _,e=tx.Exec(ctx,"SELECT pathfinder.ensure_sensor_control_cohort(($1::timestamptz AT TIME ZONE 'UTC')::date,$2,$3::text[])",day,space,members);e!=nil{return false,e}
  if _,e=inspectPlacement(ctx,tx,spaces,maxRetentionLeaves);e!=nil{return false,e}
 }
 tag,e:=tx.Exec(ctx,"DELETE FROM pathfinder.sensor_control_demand WHERE cohort_day=($1::timestamptz AT TIME ZONE 'UTC')::date",day);if e!=nil{return false,e}
 if tag.RowsAffected()!=1{return false,errors.New("control demand row changed")}
 if e=tx.Commit(ctx);e!=nil{return false,e}
 return admitted,nil
}
