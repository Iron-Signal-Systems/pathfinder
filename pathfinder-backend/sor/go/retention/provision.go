package retention

import (
 "context"
 "errors"
 "fmt"
 "time"

 "github.com/jackc/pgx/v5"
)

// ProvisionObservations ensures one UTC observation day and its related
// child partitions exist on FAST. Each day is a separate transaction.
// Only today and bounded future days are provisioned automatically;
// historical backfill requires an explicitly reviewed migration.
func ProvisionObservations(ctx context.Context,conn *pgx.Conn,spaces map[string]Tier,fastSpace string,aheadDays int)(int,error){
 return provisionObservationsAt(ctx,conn,spaces,fastSpace,aheadDays,time.Time{})
}

func provisionObservationsAt(ctx context.Context,conn *pgx.Conn,spaces map[string]Tier,fastSpace string,aheadDays int,fixtureNow time.Time)(int,error){
 if ctx==nil||conn==nil||spaces[fastSpace]!=Fast||aheadDays<0||aheadDays>14{return 0,errors.New("invalid observation provisioning configuration")}
 if _,ok:=ctx.Deadline();!ok{return 0,errors.New("bounded maintenance context required")}
 var now time.Time
 if e:=conn.QueryRow(ctx,"SELECT clock_timestamp()").Scan(&now);e!=nil{return 0,e}
 if !fixtureNow.IsZero(){now=fixtureNow}
 now=now.UTC()
 ready,e:=provisionedHorizon(ctx,conn,spaces,fastSpace,"observations",now,aheadDays);if e!=nil{return 0,e};if ready{return 0,nil}
 day:=time.Date(now.Year(),now.Month(),now.Day(),0,0,0,0,time.UTC)
 created:=0
 for i:=0;i<=aheadDays;i++{
  if e:=ctx.Err();e!=nil{return created,e}
  ok,e:=provisionObservationDay(ctx,conn,spaces,fastSpace,day.AddDate(0,0,i))
  if e!=nil{return created,e}
  if ok{created++}
 }
 return created,nil
}

func provisionObservationDay(ctx context.Context,conn *pgx.Conn,spaces map[string]Tier,fastSpace string,day time.Time)(bool,error){
 tx,e:=conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.ReadCommitted});if e!=nil{return false,e}
 defer tx.Rollback(context.Background())
 for _,q:=range []string{"SET LOCAL timezone='UTC'","SET LOCAL datestyle='ISO, YMD'","SET LOCAL search_path=pg_catalog,pg_temp","SET LOCAL lock_timeout='2s'","SET LOCAL statement_timeout='60s'"}{
  if _,e=tx.Exec(ctx,q);e!=nil{return false,e}
 }
 var db string
 var exists bool
 if e=tx.QueryRow(ctx,"SELECT current_database(), EXISTS(SELECT 1 FROM pg_tablespace WHERE spcname=$1)",fastSpace).Scan(&db,&exists);e!=nil{return false,e}
 if db!="pathfinder_c1_clone"||!exists{return false,errors.New("authorized development clone and configured FAST tablespace required")}
 if e=lockObservationMaintenance(ctx,tx);e!=nil{return false,e}
 var admitted bool
 if e=tx.QueryRow(ctx,"SELECT admitted_from <= $1 FROM pathfinder.sensor_retention_floor WHERE stream='observations' FOR UPDATE",day).Scan(&admitted);e!=nil{return false,e}
 if !admitted{return false,errors.New("refusing to provision below observation admission floor")}
 parents:=[]string{"sensor_observation","sensor_dns_question","sensor_dns_record","sensor_enrichment_name"}
 for _,parent:=range parents{
  if _,e=tx.Exec(ctx,"LOCK TABLE ONLY "+pgx.Identifier{"pathfinder",parent}.Sanitize()+" IN SHARE UPDATE EXCLUSIVE MODE");e!=nil{return false,e}
 }
 var unsafe bool
 if e=tx.QueryRow(ctx,`SELECT
 (SELECT count(*) FROM pg_class p JOIN pg_namespace n ON n.oid=p.relnamespace WHERE n.nspname='pathfinder' AND p.relname::text=ANY($1::text[]) AND p.relkind='p')<>4
 OR EXISTS(SELECT 1 FROM pg_inherits i JOIN pg_class p ON p.oid=i.inhparent JOIN pg_class c ON c.oid=i.inhrelid JOIN pg_namespace n ON n.oid=p.relnamespace WHERE n.nspname='pathfinder' AND p.relname::text=ANY($1::text[]) AND (c.relkind<>'r' OR c.relnamespace<>p.relnamespace OR i.inhdetachpending OR pg_get_expr(c.relpartbound,c.oid) !~ $re$^FOR VALUES FROM \('[^']+'\) TO \('[^']+'\)$re$))`,parents).Scan(&unsafe);e!=nil{return false,e}
 if unsafe{return false,errors.New("unsupported observation partition topology")}
 end:=day.AddDate(0,0,1)
 find:=func()(bool,error){
  inv,e:=inspectPlacement(ctx,tx,spaces,maxRetentionLeaves);if e!=nil{return false,e}
  for _,g:=range inv.Candidates{
   if g.Family!="observations"||!g.Start.Before(end)||!day.Before(g.End){continue}
   if !g.Start.Equal(day)||!g.End.Equal(end)||!g.PlacementOK||g.Tier!=Fast{return false,errors.New("overlapping or incomplete FAST observation cohort")}
   return true,nil
  }
  return false,nil
 }
 found,e:=find();if e!=nil{return false,e}
 if found{return false,tx.Commit(ctx)}
 // The time literals are formatted by the database and identifiers quoted
 // by pgx. Never interpolate configuration or sensor values into DDL.
 if _,e=tx.Exec(ctx,"SELECT set_config('default_tablespace',$1,true)",fastSpace);e!=nil{return false,e}
 var bounds string
 if e=tx.QueryRow(ctx,"SELECT format('FOR VALUES FROM (%L) TO (%L)',$1::timestamptz,$2::timestamptz)",day,end).Scan(&bounds);e!=nil{return false,e}
 for _,parent:=range parents{
  leaf:=parent+"_"+day.Format("20060102")
  q:="CREATE TABLE "+pgx.Identifier{"pathfinder",leaf}.Sanitize()+" PARTITION OF "+pgx.Identifier{"pathfinder",parent}.Sanitize()+" "+bounds+" TABLESPACE "+pgx.Identifier{fastSpace}.Sanitize()
  if _,e=tx.Exec(ctx,q);e!=nil{return false,fmt.Errorf("create observation leaf %s: %w",leaf,e)}
 }
 found,e=find();if e!=nil{return false,e}
 if !found{return false,errors.New("new observation cohort failed placement verification")}
 if e=tx.Commit(ctx);e!=nil{return false,e}
 return true,nil
}
