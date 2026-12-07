package retention

import (
 "context"
 "errors"
 "fmt"
 "time"

 "github.com/jackc/pgx/v5"
)

// ProvisionCorrelationDay prepares one aggregate day in the same tier as
// its canonical observation cohort. Historical backfill is allowed only
// for retained, complete observation cohorts above the admission floor.
// Provision separately from publication; never do DDL in the ingest path.
func ProvisionCorrelationDay(ctx context.Context,conn *pgx.Conn,spaces map[string]Tier,day time.Time)(bool,error){
 if ctx==nil||conn==nil||day.IsZero(){return false,errors.New("invalid correlation provisioning request")}
 if _,ok:=ctx.Deadline();!ok{return false,errors.New("bounded maintenance context required")}
 day=day.UTC()
 if day.Hour()!=0||day.Minute()!=0||day.Second()!=0||day.Nanosecond()!=0{return false,errors.New("UTC day boundary required")}
 end:=day.AddDate(0,0,1)
 // Most passes need no DDL. Check canonical and aggregate placement
 // in one read-only snapshot, without locking the observation floor.
 read,e:=conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.RepeatableRead,AccessMode:pgx.ReadOnly});if e!=nil{return false,e}
 defer read.Rollback(context.Background())
 if e=correlationProvisionSettings(ctx,read);e!=nil{return false,e}
 space,e:=correlationDaySpace(ctx,read,spaces,day,end);if e!=nil{return false,e}
 found,e:=findCorrelationDay(ctx,read,day,end,space);if e!=nil{return false,e}
 if e=read.Commit(ctx);e!=nil{return false,e}
 if found{return false,nil}

 // Only missing aggregate days require DDL. Drain live observation
 // workers before taking any exclusive floor or relation locks.
 tx,e:=conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.ReadCommitted});if e!=nil{return false,e}
 defer tx.Rollback(context.Background())
 if e=correlationProvisionSettings(ctx,tx);e!=nil{return false,e}
 if e=lockObservationMaintenance(ctx,tx);e!=nil{return false,e}
 var locked string
 if e=tx.QueryRow(ctx,"SELECT stream FROM pathfinder.sensor_retention_floor WHERE stream='observations' FOR UPDATE").Scan(&locked);e!=nil{return false,e}
 if _,e=tx.Exec(ctx,"LOCK TABLE ONLY pathfinder.sensor_observation IN SHARE UPDATE EXCLUSIVE MODE");e!=nil{return false,e}
 if _,e=tx.Exec(ctx,"LOCK TABLE ONLY pathfinder_correlation.hourly_relationship IN SHARE UPDATE EXCLUSIVE MODE");e!=nil{return false,e}
 // Revalidate after obtaining the maintenance fence; the day may have
 // moved, expired, or been provisioned since the read-only snapshot.
 space,e=correlationDaySpace(ctx,tx,spaces,day,end);if e!=nil{return false,e}
 found,e=findCorrelationDay(ctx,tx,day,end,space);if e!=nil{return false,e}
 if found{return false,tx.Commit(ctx)}
 if _,e=tx.Exec(ctx,"SELECT set_config('default_tablespace',$1,true)",space);e!=nil{return false,e}
 var bounds string
 if e=tx.QueryRow(ctx,"SELECT format('FOR VALUES FROM (%L) TO (%L)',$1::timestamptz,$2::timestamptz)",day,end).Scan(&bounds);e!=nil{return false,e}
 leaf:=pgx.Identifier{"pathfinder_correlation","hourly_relationship_"+day.Format("20060102")}.Sanitize()
 if _,e=tx.Exec(ctx,"CREATE TABLE "+leaf+" PARTITION OF pathfinder_correlation.hourly_relationship "+bounds+" WITH (fillfactor=70) TABLESPACE "+pgx.Identifier{space}.Sanitize());e!=nil{return false,fmt.Errorf("create correlation day: %w",e)}
 found,e=findCorrelationDay(ctx,tx,day,end,space);if e!=nil{return false,e}
 if !found{return false,errors.New("correlation partition placement verification failed")}
 if e=tx.Commit(ctx);e!=nil{return false,e}
 return true,nil
}

func correlationProvisionSettings(ctx context.Context,tx pgx.Tx)error{
 for _,q:=range []string{"SET LOCAL timezone='UTC'","SET LOCAL datestyle='ISO, YMD'","SET LOCAL search_path=pg_catalog,pg_temp","SET LOCAL lock_timeout='2s'","SET LOCAL statement_timeout='60s'"}{
  if _,e:=tx.Exec(ctx,q);e!=nil{return e}
 }
 return nil
}

func correlationDaySpace(ctx context.Context,tx pgx.Tx,spaces map[string]Tier,day,end time.Time)(string,error){
 var e error
 var db string
 if e=tx.QueryRow(ctx,"SELECT current_database()").Scan(&db);e!=nil{return "",e}
 if db!="pathfinder_c1_clone"{return false,errors.New("authorized SoR clone required")}
 var admitted bool
 if e=tx.QueryRow(ctx,"SELECT admitted_from <= $1 FROM pathfinder.sensor_retention_floor WHERE stream='observations'",day).Scan(&admitted);e!=nil{return false,e}
 if !admitted{return false,errors.New("correlation day below observation admission floor")}
 inv,e:=inspectPlacement(ctx,tx,spaces,maxRetentionLeaves);if e!=nil{return false,e}
 var tier Tier
 for _,g:=range inv.Candidates{
  if g.Family=="observations"&&g.Start.Equal(day)&&g.End.Equal(end)&&g.PlacementOK{tier=g.Tier;break}
 }
 if tier!=Fast&&tier!=Warm&&tier!=Cold{return false,errors.New("complete retained observation cohort required")}
 space:=""
 for name,t:=range spaces{if t==tier{if space!=""{return false,errors.New("ambiguous correlation tablespace mapping")};space=name}}
 if space==""{return false,errors.New("missing correlation tablespace")}
 return space,nil
}

func findCorrelationDay(ctx context.Context,tx pgx.Tx,day,end time.Time,space string)(bool,error){
  rows,e:=tx.Query(ctx,`WITH db AS (SELECT dattablespace FROM pg_database WHERE datname=current_database()),
  leaves AS (
   SELECT c.oid,c.relname,c.reltoastrelid,c.relkind,c.relnamespace,i.inhdetachpending,
   regexp_match(pg_get_expr(c.relpartbound,c.oid),$re$^FOR VALUES FROM \('([^']+)'\) TO \('([^']+)'\)$re$) bounds,
   coalesce(nullif(c.reltablespace,0),db.dattablespace) space
   FROM pg_inherits i JOIN pg_class c ON c.oid=i.inhrelid CROSS JOIN db
   WHERE i.inhparent='pathfinder_correlation.hourly_relationship'::regclass
  )
  SELECT l.relname::text,l.bounds[1]::timestamptz,l.bounds[2]::timestamptz,t.spcname::text,
   l.relkind='r' AND l.relnamespace='pathfinder_correlation'::regnamespace AND NOT l.inhdetachpending
   AND NOT EXISTS(SELECT 1 FROM pg_index i JOIN pg_class x ON x.oid=i.indexrelid
    WHERE i.indrelid IN(l.oid,l.reltoastrelid) AND (NOT i.indisvalid OR coalesce(nullif(x.reltablespace,0),db.dattablespace)<>l.space))
   AND NOT EXISTS(SELECT 1 FROM pg_class x WHERE x.oid=l.reltoastrelid AND coalesce(nullif(x.reltablespace,0),db.dattablespace)<>l.space)
  FROM leaves l JOIN pg_tablespace t ON t.oid=l.space CROSS JOIN db LIMIT 2049`)
  if e!=nil{return false,e};defer rows.Close()
  n:=0;found:=false
  for rows.Next(){
   var name,actual string;var start,stop *time.Time;var aligned bool
   if e=rows.Scan(&name,&start,&stop,&actual,&aligned);e!=nil{return false,e}
   n++
   if n>2048||start==nil||stop==nil||!aligned{return false,errors.New("unsupported correlation partition topology")}
   if !start.Before(end)||!day.Before(*stop){continue}
   if found||!start.Equal(day)||!stop.Equal(end){return false,errors.New("overlapping correlation partition")}
   if actual!=space{return false,errors.New("correlation partition requires tier reconciliation")}
   found=true
  }
  return found,rows.Err()
}
