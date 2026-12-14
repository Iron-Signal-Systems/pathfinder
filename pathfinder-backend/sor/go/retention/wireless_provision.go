package retention

import (
 "context"
 "errors"
 "fmt"
 "time"

 "github.com/jackc/pgx/v5"
)

// All three source streams and the shared hourly parent form a UTC-day
// provisioning unit. The derived leaf is shared across wireless streams;
// its future expiration must coordinate all three floors.
type wirelessParent struct{ schema,name string }
var wirelessParents=[]wirelessParent{
 {"pathfinder","sensor_wifi_observation"},
 {"pathfinder","sensor_bt_classic_observation"},
 {"pathfinder","sensor_ble_observation"},
 {"pathfinder_correlation","wireless_hourly_relationship"},
}
var wirelessStreams=[]string{"bluetooth_classic","bluetooth_le","wifi"}

// ProvisionWirelessCandidate prepares today and the configured future
// horizon on FAST. It is not called by the live scheduler yet. Existing
// cohorts are checked in a read-only snapshot; DDL is executed only for
// missing days, outside ingestion. No historical backfill or floor advance.
func ProvisionWirelessCandidate(ctx context.Context,conn *pgx.Conn,spaces map[string]Tier,fastSpace string,aheadDays int)(int,error){
 return provisionWirelessCandidateAt(ctx,conn,spaces,fastSpace,aheadDays,time.Time{})
}
func provisionWirelessCandidateAt(ctx context.Context,conn *pgx.Conn,spaces map[string]Tier,fastSpace string,aheadDays int,fixtureNow time.Time)(int,error){
 if ctx==nil||conn==nil||fastSpace==""||spaces[fastSpace]!=Fast||aheadDays<0||aheadDays>14{return 0,errors.New("invalid wireless provisioning settings")}
 if _,ok:=ctx.Deadline();!ok{return 0,errors.New("bounded wireless provisioning context required")}
 var now time.Time
 if e:=conn.QueryRow(ctx,"SELECT clock_timestamp()").Scan(&now);e!=nil{return 0,e}
 if !fixtureNow.IsZero(){now=fixtureNow}
 day:=dayStartUTC(now)
 read,e:=conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.RepeatableRead,AccessMode:pgx.ReadOnly});if e!=nil{return 0,e}
 defer read.Rollback(context.Background())
 if e=correlationProvisionSettings(ctx,read);e!=nil{return 0,e}
 if e=wirelessProvisionAuthority(ctx,read,fastSpace,day,false);e!=nil{return 0,e}
 inventory,e:=wirelessProvisionInventory(ctx,read);if e!=nil{return 0,e}
 missing:=make([]time.Time,0,aheadDays+1)
 for i:=0;i<=aheadDays;i++{
  d:=day.AddDate(0,0,i)
  n,e:=wirelessDayCount(inventory,d,fastSpace);if e!=nil{return 0,e}
  if n!=len(wirelessParents){missing=append(missing,d)}
 }
 if e=read.Commit(ctx);e!=nil{return 0,e}
 created:=0
 for _,d:=range missing{
  if e=ctx.Err();e!=nil{return created,e}
  ok,e:=provisionWirelessCandidateDay(ctx,conn,fastSpace,d)
  if e!=nil{return created,e};if ok{created++}
 }
 return created,nil
}

func wirelessProvisionAuthority(ctx context.Context,tx pgx.Tx,space string,day time.Time,lock bool)error{
 var db,role string;var exists bool
 if e:=tx.QueryRow(ctx,"SELECT current_database(),current_user,EXISTS(SELECT 1 FROM pg_tablespace WHERE spcname=$1)",space).Scan(&db,&role,&exists);e!=nil{return e}
 if db!="pathfinder_c1_clone"||role!="postgres"||!exists{return errors.New("authorized owner clone and configured FAST tablespace required")}
 // Same floor authority as A and correlation. Stable lock order for the
 // shared derived day. Never hold relation locks while waiting on floors.
 query:="SELECT stream, admitted_from <= $2::timestamptz AND (admitted_from='-infinity'::timestamptz OR admitted_from=date_trunc('day',admitted_from)) FROM pathfinder.sensor_retention_floor WHERE stream=ANY($1::text[]) ORDER BY stream"
 if lock{query+=" FOR UPDATE"}
 rows,e:=tx.Query(ctx,query,wirelessStreams,day);if e!=nil{return e};defer rows.Close()
 n:=0
 for rows.Next(){var stream string;var admitted bool;if e=rows.Scan(&stream,&admitted);e!=nil{return e};if n>=len(wirelessStreams)||stream!=wirelessStreams[n]||!admitted{return errors.New("wireless day below or incompatible with retention floor")};n++}
 if e=rows.Err();e!=nil{return e}
 if n!=len(wirelessStreams){return errors.New("incomplete wireless floor roster")}
 return nil
}

type wirelessLeaf struct{
 parent int
 start,end time.Time
 space string
 name string
}
func wirelessProvisionInventory(ctx context.Context,tx pgx.Tx)([]wirelessLeaf,error){
 // Check the fixed roster, topology, heap/index/TOAST placement in one
 // catalog snapshot. Missing leaves are allowed, missing parents are not.
 // No default/nested/detach-pending partitions are accepted.
 schemas,names:=make([]string,0,4),make([]string,0,4)
 for _,p:=range wirelessParents{schemas=append(schemas,p.schema);names=append(names,p.name)}
 rows,e:=tx.Query(ctx,`WITH roster AS (
 SELECT * FROM unnest($1::text[],$2::text[]) WITH ORDINALITY AS x(schema_name,parent_name,ord)
 ), db AS (SELECT dattablespace FROM pg_database WHERE datname=current_database())
 SELECT r.ord, p.oid IS NOT NULL AND p.relkind='p',
 c.oid IS NOT NULL,
 CASE WHEN c.oid IS NULL THEN true ELSE c.relkind='r' AND c.relnamespace=p.relnamespace AND NOT i.inhdetachpending
 AND bounds.b IS NOT NULL AND NOT EXISTS(
 SELECT 1 FROM pg_index ix JOIN pg_class z ON z.oid=ix.indexrelid
 WHERE ix.indrelid IN(c.oid,c.reltoastrelid) AND
 (NOT ix.indisvalid OR NOT ix.indisready OR coalesce(nullif(z.reltablespace,0),db.dattablespace)<>coalesce(nullif(c.reltablespace,0),db.dattablespace)))
 AND NOT EXISTS(SELECT 1 FROM pg_class z WHERE z.oid=c.reltoastrelid AND coalesce(nullif(z.reltablespace,0),db.dattablespace)<>coalesce(nullif(c.reltablespace,0),db.dattablespace))
 END,
 bounds.b[1]::date,bounds.b[2]::date,t.spcname::text,c.relname::text
 FROM roster r CROSS JOIN db
 LEFT JOIN pg_namespace n ON n.nspname=r.schema_name
 LEFT JOIN pg_class p ON p.relnamespace=n.oid AND p.relname=r.parent_name
 LEFT JOIN pg_inherits i ON i.inhparent=p.oid
 LEFT JOIN pg_class c ON c.oid=i.inhrelid
 LEFT JOIN LATERAL (SELECT regexp_match(pg_get_expr(c.relpartbound,c.oid),$re$^FOR VALUES FROM \('([0-9]{4}-[0-9]{2}-[0-9]{2})'\) TO \('([0-9]{4}-[0-9]{2}-[0-9]{2})'\)$re$) b) bounds ON true
 LEFT JOIN pg_tablespace t ON t.oid=coalesce(nullif(c.reltablespace,0),db.dattablespace)
 LIMIT 8193`,schemas,names)
 if e!=nil{return nil,e};defer rows.Close()
 leaves:=make([]wirelessLeaf,0);seen:=map[int]bool{};count:=0
 for rows.Next(){
  count++;if count>8192{return nil,errors.New("wireless catalog bound exceeded")}
  var ord int64;var parent,hasLeaf,safe bool;var start,end *time.Time;var space,name *string
  if e=rows.Scan(&ord,&parent,&hasLeaf,&safe,&start,&end,&space,&name);e!=nil{return nil,e}
  if ord<1||ord>int64(len(wirelessParents))||!parent||!safe{return nil,errors.New("unsupported wireless partition topology or placement")}
  seen[int(ord)]=true
  if !hasLeaf{continue}
  if start==nil||end==nil||space==nil||name==nil||!end.Equal(start.AddDate(0,0,1)){return nil,errors.New("wireless partition must cover exactly one UTC day")}
  leaves=append(leaves,wirelessLeaf{int(ord),start.UTC(),end.UTC(),*space,*name})
 }
 if e=rows.Err();e!=nil{return nil,e}
 if len(seen)!=len(wirelessParents){return nil,errors.New("wireless parent roster incomplete")}
 return leaves,nil
}

func wirelessDayCount(leaves []wirelessLeaf,day time.Time,space string)(int,error){
 end:=day.AddDate(0,0,1);seen:=map[int]bool{}
 for _,l:=range leaves{
  if !l.start.Before(end)||!day.Before(l.end){continue}
  if seen[l.parent]||!l.start.Equal(day)||!l.end.Equal(end)||l.space!=space{return 0,errors.New("overlapping or non-FAST wireless cohort")}
  seen[l.parent]=true
 }
 return len(seen),nil
}
func provisionWirelessCandidateDay(ctx context.Context,conn *pgx.Conn,space string,day time.Time)(bool,error){
 if !day.Equal(dayStartUTC(day)){return false,errors.New("wireless UTC day required")}
 tx,e:=conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.ReadCommitted});if e!=nil{return false,e}
 defer tx.Rollback(context.Background())
 if e=correlationProvisionSettings(ctx,tx);e!=nil{return false,e}
 if e=wirelessProvisionAuthority(ctx,tx,space,day,true);e!=nil{return false,e}
 for _,p:=range wirelessParents{
  if _,e=tx.Exec(ctx,"LOCK TABLE ONLY "+pgx.Identifier{p.schema,p.name}.Sanitize()+" IN SHARE UPDATE EXCLUSIVE MODE");e!=nil{return false,e}
 }
 inventory,e:=wirelessProvisionInventory(ctx,tx);if e!=nil{return false,e}
 n,e:=wirelessDayCount(inventory,day,space);if e!=nil{return false,e}
 if n==len(wirelessParents){return false,tx.Commit(ctx)}
 if _,e=tx.Exec(ctx,"SELECT set_config('default_tablespace',$1,true)",space);e!=nil{return false,e}
 var bounds string
 if e=tx.QueryRow(ctx,"SELECT format('FOR VALUES FROM (%L) TO (%L)',$1::date,$2::date)",day,day.AddDate(0,0,1)).Scan(&bounds);e!=nil{return false,e}
 for i,p:=range wirelessParents{
  found:=false;for _,l:=range inventory{if l.parent==i+1&&l.start.Equal(day){found=true;break}}
  if found{continue}
  leaf:=pgx.Identifier{p.schema,p.name+"_"+day.Format("20060102")}.Sanitize()
  q:="CREATE TABLE "+leaf+" PARTITION OF "+pgx.Identifier{p.schema,p.name}.Sanitize()+" "+bounds
  if p.schema=="pathfinder_correlation"{q+=" WITH (fillfactor=70)"}
  q+=" TABLESPACE "+pgx.Identifier{space}.Sanitize()
  if _,e=tx.Exec(ctx,q);e!=nil{return false,fmt.Errorf("wireless day %s: %w",leaf,e)}
 }
 inventory,e=wirelessProvisionInventory(ctx,tx);if e!=nil{return false,e}
 n,e=wirelessDayCount(inventory,day,space);if e!=nil{return false,e}
 if n!=len(wirelessParents){return false,errors.New("wireless cohort publication incomplete")}
 return true,tx.Commit(ctx)
}
