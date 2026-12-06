package retention

import (
 "context"
 "errors"
 "time"

 "github.com/jackc/pgx/v5"
)

// Called with the observation stream fence held. Missing aggregate days
// are legal before backfill; an existing day moves with the source.
func moveCorrelationDay(ctx context.Context,tx pgx.Tx,start,end time.Time,dest string)error{
 var installed bool
 if e:=tx.QueryRow(ctx,"SELECT to_regclass('pathfinder_correlation.hourly_relationship') IS NOT NULL").Scan(&installed);e!=nil{return e}
 if !installed{return nil}
 if _,e:=tx.Exec(ctx,"LOCK TABLE ONLY pathfinder_correlation.hourly_relationship IN SHARE UPDATE EXCLUSIVE MODE");e!=nil{return e}
 rows,e:=tx.Query(ctx,`WITH leaves AS (
 SELECT c.relname::text name, c.relkind,c.relnamespace,i.inhdetachpending,
 regexp_match(pg_get_expr(c.relpartbound,c.oid),$re$^FOR VALUES FROM \('([^']+)'\) TO \('([^']+)'\)$re$) bounds
 FROM pg_inherits i JOIN pg_class c ON c.oid=i.inhrelid
 WHERE i.inhparent='pathfinder_correlation.hourly_relationship'::regclass)
 SELECT name,bounds[1]::timestamptz,bounds[2]::timestamptz,
 relkind='r' AND relnamespace='pathfinder_correlation'::regnamespace AND NOT inhdetachpending
 FROM leaves LIMIT 2049`)
 if e!=nil{return e}
 leaf:="";n:=0
 for rows.Next(){
  var name string;var lo,hi *time.Time;var safe bool
  if e=rows.Scan(&name,&lo,&hi,&safe);e!=nil{rows.Close();return e}
  n++
  if n>2048||!safe||lo==nil||hi==nil{rows.Close();return errors.New("unsupported correlation movement topology")}
  if !lo.Before(end)||!start.Before(*hi){continue}
  if leaf!=""||!lo.Equal(start)||!hi.Equal(end){rows.Close();return errors.New("correlation movement bounds mismatch")}
  leaf=name
 }
 e=rows.Err();rows.Close();if e!=nil{return e}
 if leaf==""{return nil}
 name:=pgx.Identifier{"pathfinder_correlation",leaf}.Sanitize()
 if _,e=tx.Exec(ctx,"LOCK TABLE ONLY "+name+" IN ACCESS EXCLUSIVE MODE");e!=nil{return e}
 if e=moveLeaf(ctx,tx,"pathfinder_correlation",leaf,dest);e!=nil{return e}
 var aligned bool
 if e=tx.QueryRow(ctx,`WITH db AS(SELECT dattablespace FROM pg_database WHERE datname=current_database()),
 leaf AS(SELECT oid,reltoastrelid,coalesce(nullif(reltablespace,0),db.dattablespace) space FROM pg_class CROSS JOIN db WHERE oid=$1::text::regclass)
 SELECT t.spcname=$2 AND NOT EXISTS(SELECT 1 FROM pg_index i JOIN pg_class c ON c.oid=i.indexrelid WHERE i.indrelid IN(leaf.oid,leaf.reltoastrelid) AND (NOT i.indisvalid OR coalesce(nullif(c.reltablespace,0),db.dattablespace)<>leaf.space))
 AND NOT EXISTS(SELECT 1 FROM pg_class c WHERE c.oid=leaf.reltoastrelid AND coalesce(nullif(c.reltablespace,0),db.dattablespace)<>leaf.space)
 FROM leaf JOIN pg_tablespace t ON t.oid=leaf.space CROSS JOIN db`,name,dest).Scan(&aligned);e!=nil{return e}
 if !aligned{return errors.New("correlation post-move placement mismatch")}
 return nil
}
