package retention

import (
 "context"
 "errors"
 "time"
 "github.com/jackc/pgx/v5"
)

// Read-only fast path. No floor row or partition DDL locks are acquired
// when all requested cohorts already exist. A missing cohort falls
// through to the original locked provisioner, which revalidates before DDL.
func provisionedHorizon(ctx context.Context,conn *pgx.Conn,spaces map[string]Tier,fastSpace,family string,at time.Time,ahead int)(bool,error){
 tx,e:=conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.RepeatableRead,AccessMode:pgx.ReadOnly});if e!=nil{return false,e}
 defer tx.Rollback(context.Background())
 for _,q:=range []string{"SET LOCAL timezone='UTC'","SET LOCAL datestyle='ISO, YMD'","SET LOCAL lock_timeout='2s'","SET LOCAL statement_timeout='15s'"}{if _,e=tx.Exec(ctx,q);e!=nil{return false,e}}
 var db string;var exists bool
 if e=tx.QueryRow(ctx,"SELECT current_database(), EXISTS(SELECT 1 FROM pg_tablespace WHERE spcname=$1)",fastSpace).Scan(&db,&exists);e!=nil{return false,e}
 if db!="pathfinder_c1_clone"||!exists{return false,errors.New("authorized development clone and configured FAST tablespace required")}
 inv,e:=inspectPlacement(ctx,tx,spaces,maxRetentionLeaves);if e!=nil{return false,e}
 var offset time.Duration
 if family=="conntrack"{
  found:=false
  for _,g:=range inv.Candidates{
   if g.Family!=family{continue}
   if !g.PlacementOK||g.End.Sub(g.Start)!=24*time.Hour{return false,errors.New("unsupported conntrack partition alignment or placement")}
   o:=g.Start.Sub(dayStartUTC(g.Start))
   if found&&o!=offset{return false,errors.New("mixed conntrack UTC alignment requires explicit migration")}
   offset=o;found=true
  }
  if !found{return false,errors.New("no existing conntrack alignment anchor")}
 }
 day:=dayStartUTC(at).Add(offset);if at.Before(day){day=day.AddDate(0,0,-1)}
 var admitted bool
 if e=tx.QueryRow(ctx,"SELECT admitted_from <= $1 FROM pathfinder.sensor_retention_floor WHERE stream=$2",day,family).Scan(&admitted);e!=nil{return false,e}
 if !admitted{return false,errors.New("refusing to provision below admission floor")}
 for i:=0;i<=ahead;i++{
  start:=day.AddDate(0,0,i);end:=start.AddDate(0,0,1)
  found:=false
  for _,g:=range inv.Candidates{
   if g.Family!=family||!g.Start.Before(end)||!start.Before(g.End){continue}
   if !g.Start.Equal(start)||!g.End.Equal(end)||!g.PlacementOK||g.Tier!=Fast{return false,errors.New("overlapping or incomplete FAST cohort")}
   found=true
  }
  if !found{return false,nil}
 }
 return true,tx.Commit(ctx)
}
