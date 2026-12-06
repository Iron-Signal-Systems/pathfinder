package retention

import (
 "context"
 "errors"
 "time"

 "github.com/jackc/pgx/v5"
)

// expireCorrelationDay runs within the existing observation expiration
// transaction, after locking the observation admission row and source
// leaves. Correlation publication takes a shared lock on that same row.
// No source cohort may expire with missing installed projection coverage.
// Legacy installations without the correlation schema are still supported
// for isolated retention testing; deployment must install the schema first.
func expireCorrelationDay(ctx context.Context,tx pgx.Tx,start,end time.Time)error{
 var installed bool
 if e:=tx.QueryRow(ctx,"SELECT EXISTS(SELECT 1 FROM pg_namespace WHERE nspname='pathfinder_correlation')").Scan(&installed);e!=nil{return e}
 if !installed{return nil}
 if _,e:=tx.Exec(ctx,"LOCK TABLE ONLY pathfinder_correlation.hourly_relationship IN ACCESS EXCLUSIVE MODE");e!=nil{return e}
 var pending bool
 if e:=tx.QueryRow(ctx,`SELECT EXISTS(
 SELECT 1 FROM pathfinder.sensor_batch b LEFT JOIN pathfinder_correlation.batch_coverage c ON c.batch_id=b.batch_id
 WHERE b.stream='observations' AND b.first_observed_at<$2 AND b.last_observed_at>=$1
 AND (c.batch_id IS NULL OR c.projection_version<>1 OR c.source_records<>b.record_count))`,start,end).Scan(&pending);e!=nil{return e}
 if pending{return errors.New("observation correlation coverage incomplete")}
 rows,e:=tx.Query(ctx,`SELECT c.relname::text,
 (regexp_match(pg_get_expr(c.relpartbound,c.oid),$re$^FOR VALUES FROM \('([^']+)'\) TO \('([^']+)'\)$re$))[1]::timestamptz,
 (regexp_match(pg_get_expr(c.relpartbound,c.oid),$re$^FOR VALUES FROM \('([^']+)'\) TO \('([^']+)'\)$re$))[2]::timestamptz,
 c.relkind='r' AND c.relnamespace='pathfinder_correlation'::regnamespace AND NOT i.inhdetachpending
 FROM pg_inherits i JOIN pg_class c ON c.oid=i.inhrelid
 WHERE i.inhparent='pathfinder_correlation.hourly_relationship'::regclass LIMIT 2049`)
 if e!=nil{return e}
 var leaf string
 n:=0
 for rows.Next(){
  var name string;var lo,hi *time.Time;var safe bool
  if e=rows.Scan(&name,&lo,&hi,&safe);e!=nil{rows.Close();return e}
  n++
  if n>2048||!safe||lo==nil||hi==nil{rows.Close();return errors.New("unsupported correlation expiration topology")}
  if lo.Before(start){rows.Close();return errors.New("older correlation cohort requires reconciliation")}
  if !lo.Before(end)||!start.Before(*hi){continue}
  if leaf!=""||!lo.Equal(start)||!hi.Equal(end){rows.Close();return errors.New("correlation expiration bounds mismatch")}
  leaf=name
 }
 e=rows.Err();rows.Close();if e!=nil{return e}
 if leaf==""{
  // If no aggregate partition exists, require no intersecting original
  // batch. A nonempty day must have been provisioned before processing.
  var hasBatch bool
  if e=tx.QueryRow(ctx,"SELECT EXISTS(SELECT 1 FROM pathfinder.sensor_batch WHERE stream='observations' AND first_observed_at<$2 AND last_observed_at>=$1)",start,end).Scan(&hasBatch);e!=nil{return e}
  if hasBatch{return errors.New("correlation partition missing for covered observation cohort")}
  return nil
 }
 _,e=tx.Exec(ctx,"DROP TABLE "+pgx.Identifier{"pathfinder_correlation",leaf}.Sanitize()+" RESTRICT")
 return e
}
