package retention

import (
 "context"
 "errors"
 "fmt"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/jackc/pgx/v5"
)

// SnapshotExpiryReport counts actual deleted rows, including each child
// table. All counts describe committed changes only.
type SnapshotExpiryReport struct {
 Parents int64
 Children map[string]int64
}

// ExpireSnapshots expires a bounded UTC day of low-volume identity or
// health snapshots. The original schema and PK/FK contracts are unchanged.
// Unlike large observation cohorts, these small tables use ordinary MVCC
// deletion. Physical tier migration of these tables is not implemented.
// Explicit activation requires native acceptance and late-batch handling.
func ExpireSnapshots(ctx context.Context,conn *pgx.Conn,ready string,p Policy,r ExpireRequest,batchLimit,rowLimit int)(SnapshotExpiryReport,error){
 return expireSnapshotsAt(ctx,conn,ready,p,r,batchLimit,rowLimit,time.Time{})
}

func expireSnapshotsAt(ctx context.Context,conn *pgx.Conn,ready string,p Policy,r ExpireRequest,batchLimit,rowLimit int,fixtureNow time.Time)(SnapshotExpiryReport,error){
 var zero SnapshotExpiryReport
 if ctx==nil||conn==nil||r.Start.IsZero()||!r.Start.Before(r.End)||
 r.End.Sub(r.Start)!=24*time.Hour||r.Start.UTC().Hour()!=0||r.Start.UTC().Minute()!=0||r.Start.UTC().Second()!=0||r.Start.Nanosecond()!=0||
 batchLimit<1||batchLimit>10000||rowLimit<1||rowLimit>100000{return zero,errors.New("invalid bounded snapshot expiration request")}
 if _,ok:=ctx.Deadline();!ok{return zero,errors.New("bounded maintenance context required")}
 if e:=p.Validate();e!=nil{return zero,e}
 if !p.ColdExpirationEnabled{return zero,errors.New("expiration disabled")}
 var parent,key string
 var children []string
 stream:=sensoringest.Stream(r.Family)
 switch stream{
 case sensoringest.Identity:
  parent="sensor_identity_snapshot";key="snapshot_id";children=[]string{"sensor_identity_endpoint"}
 case sensoringest.Health:
  parent="sensor_health";key="health_id";children=[]string{"sensor_health_interface","sensor_health_storage","sensor_health_lifecycle"}
 default:return zero,errors.New("unsupported snapshot family")
 }
 tx,e:=conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.ReadCommitted});if e!=nil{return zero,e}
 defer tx.Rollback(context.Background())
 for _,q:=range []string{"SET LOCAL timezone='UTC'","SET LOCAL search_path=pg_catalog,pg_temp","SET LOCAL lock_timeout='2s'","SET LOCAL statement_timeout='60s'"}{
  if _,e=tx.Exec(ctx,q);e!=nil{return zero,e}
 }
 var db string
 var guard,previous bool
 if e=tx.QueryRow(ctx,`SELECT current_database(),
 EXISTS(SELECT 1 FROM pg_trigger WHERE tgrelid='pathfinder.sensor_batch'::regclass AND tgname='sensor_batch_retention_admission' AND tgenabled IN ('O','A') AND tgfoid='pathfinder.check_sensor_retention_admission()'::regprocedure),
 EXISTS(SELECT 1 FROM pg_namespace WHERE nspname IN ('pathfinder_retention_previous','pathfinder_retention_stage'))`).Scan(&db,&guard,&previous);e!=nil{return zero,e}
 if db!="pathfinder_c1_clone"||!guard||previous{return zero,errors.New("development clone, admission fence and completed migration required")}
 var admitted bool
 if e=tx.QueryRow(ctx,"SELECT admitted_from <= $1 FROM pathfinder.sensor_retention_floor WHERE stream=$2 FOR UPDATE",r.Start.UTC(),r.Family).Scan(&admitted);e!=nil{return zero,e}
 if !admitted{return zero,errors.New("snapshot cohort is below admission floor")}
 table:=pgx.Identifier{"pathfinder",parent}.Sanitize()
 column:=pgx.Identifier{key}.Sanitize()
 // Prevent direct child writes during expiration. A is already fenced at
 // batch admission. These locks also prevent concurrent schema changes.
 for _,name:=range append([]string{parent},children...){
  if _,e=tx.Exec(ctx,"LOCK TABLE ONLY "+pgx.Identifier{"pathfinder",name}.Sanitize()+" IN SHARE ROW EXCLUSIVE MODE");e!=nil{return zero,e}
 }
 var now time.Time
 if e=tx.QueryRow(ctx,"SELECT clock_timestamp()").Scan(&now);e!=nil{return zero,e}
 if !fixtureNow.IsZero(){now=fixtureNow}
 c,e:=p.At(now);if e!=nil{return zero,e}
 dest,e:=c.ClosedCohortTier(r.Start,r.End,true);if e!=nil{return zero,e}
 if dest!=Expired{return zero,errors.New("snapshot cohort has not reached expiration cutoff")}
 var older,invalid bool
 if e=tx.QueryRow(ctx,"SELECT EXISTS(SELECT 1 FROM "+table+" WHERE observed_at<$1)",r.Start.UTC()).Scan(&older);e!=nil{return zero,e}
 if older{return zero,errors.New("older snapshot rows must expire first")}
 // Check source-row membership against canonical batch metadata. Low
 // volume permits this bounded relational check; do not infer coverage
 // from batch count alone.
 if e=tx.QueryRow(ctx,"SELECT EXISTS(SELECT 1 FROM "+table+" s LEFT JOIN pathfinder.sensor_batch b ON b.batch_id=s.batch_id WHERE s.observed_at >= $1 AND s.observed_at < $2 AND (b.batch_id IS NULL OR b.stream<>$3 OR b.sensor_id<>s.sensor_id OR s.observed_at<b.first_observed_at OR s.observed_at>b.last_observed_at))",r.Start.UTC(),r.End.UTC(),r.Family).Scan(&invalid);e!=nil{return zero,e}
 if invalid{return zero,errors.New("snapshot row outside canonical batch coverage")}
 status,e:=CheckRangeBatches(ctx,tx,ready,stream,r.Start,r.End,batchLimit);if e!=nil{return zero,e}
 if !status.Complete||status.Pending!=0{return zero,errors.New("snapshot batch verification incomplete")}
 var count int64
 if e=tx.QueryRow(ctx,"SELECT count(*) FROM (SELECT 1 FROM "+table+" WHERE observed_at >= $1 AND observed_at < $2 LIMIT $3) q",r.Start.UTC(),r.End.UTC(),rowLimit+1).Scan(&count);e!=nil{return zero,e}
 if count>int64(rowLimit){return zero,errors.New("snapshot expiration exceeds parent row limit")}
 if count>0&&!status.Verified{return zero,errors.New("nonempty snapshot cohort lacks verified batch metadata")}
 report:=SnapshotExpiryReport{Children:map[string]int64{}}
 // Bound total child rows as well as parents. Abort entire transaction
 // rather than deleting part of a snapshot or advancing past live rows.
 remaining:=int64(rowLimit)-count
 for _,name:=range children{
  child:=pgx.Identifier{"pathfinder",name}.Sanitize()
  predicate:=" FROM "+child+" c JOIN "+table+" s ON c."+column+"=s."+column+" WHERE s.observed_at >= $1 AND s.observed_at < $2"
  var n int64
  if e=tx.QueryRow(ctx,"SELECT count(*) FROM (SELECT 1"+predicate+" LIMIT $3) q",r.Start.UTC(),r.End.UTC(),remaining+1).Scan(&n);e!=nil{return zero,e}
  if n>remaining{return zero,errors.New("snapshot expiration exceeds total row limit")}
  tag,e:=tx.Exec(ctx,"DELETE FROM "+child+" c USING "+table+" s WHERE c."+column+"=s."+column+" AND s.observed_at >= $1 AND s.observed_at < $2",r.Start.UTC(),r.End.UTC());if e!=nil{return zero,e}
  if tag.RowsAffected()!=n{return zero,fmt.Errorf("snapshot child count changed: %s",name)}
  report.Children[name]=n;remaining-=n
 }
 tag,e:=tx.Exec(ctx,"DELETE FROM "+table+" WHERE observed_at >= $1 AND observed_at < $2",r.Start.UTC(),r.End.UTC());if e!=nil{return zero,e}
 if tag.RowsAffected()!=count{return zero,errors.New("snapshot parent count changed")}
 report.Parents=count
 tag,e=tx.Exec(ctx,"UPDATE pathfinder.sensor_retention_floor SET admitted_from=$1 WHERE stream=$3 AND admitted_from <= $2",r.End.UTC(),r.Start.UTC(),r.Family);if e!=nil{return zero,e}
 if tag.RowsAffected()!=1{return zero,errors.New("snapshot admission floor update failed")}
 if e=tx.Commit(ctx);e!=nil{return zero,e}
 return report,nil
}
