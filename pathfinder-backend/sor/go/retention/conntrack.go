package retention

import (
 "context"
 "errors"
 "fmt"
 "time"

 "github.com/jackc/pgx/v5"
)

// Caller holds the canonical conntrack parent lock and stream admission lock.
// Lock the actual default leaf as well, and do not treat its name as proof
// of its role. A nonempty default must be reconciled, never discarded.
func checkEmptyConntrackDefault(ctx context.Context,tx pgx.Tx)error{
 var name string
 e:=tx.QueryRow(ctx,`SELECT c.relname::text FROM pg_inherits i JOIN pg_class c ON c.oid=i.inhrelid
 WHERE i.inhparent='pathfinder.sensor_conntrack_event'::regclass
 AND pg_get_expr(c.relpartbound,c.oid)='DEFAULT'
 AND c.relnamespace='pathfinder'::regnamespace AND c.relkind='r' AND NOT i.inhdetachpending`).Scan(&name)
 if errors.Is(e,pgx.ErrNoRows){return nil}
 if e!=nil{return e}
 leaf:=pgx.Identifier{"pathfinder",name}.Sanitize()
 if _,e=tx.Exec(ctx,"LOCK TABLE ONLY "+leaf+" IN ACCESS EXCLUSIVE MODE");e!=nil{return e}
 var hasRows bool
 if e=tx.QueryRow(ctx,"SELECT EXISTS(SELECT 1 FROM ONLY "+leaf+")").Scan(&hasRows);e!=nil{return e}
 if hasRows{return errors.New("nonempty conntrack DEFAULT requires reconciliation")}
 return nil
}

// ProvisionConntrack extends the current daily partition alignment using
// actual PostgreSQL UTC bounds (including legacy non-midnight boundaries).
// It does not automatically rewrite historical ranges or a nonempty DEFAULT.
func ProvisionConntrack(ctx context.Context,conn *pgx.Conn,spaces map[string]Tier,fastSpace string,aheadDays int)(int,error){
 return provisionConntrackAt(ctx,conn,spaces,fastSpace,aheadDays,time.Time{})
}

func provisionConntrackAt(ctx context.Context,conn *pgx.Conn,spaces map[string]Tier,fastSpace string,aheadDays int,fixtureNow time.Time)(int,error){
 if ctx==nil||conn==nil||spaces[fastSpace]!=Fast||aheadDays<0||aheadDays>14{return 0,errors.New("invalid conntrack provisioning configuration")}
 if _,ok:=ctx.Deadline();!ok{return 0,errors.New("bounded maintenance context required")}
 var now time.Time
 if e:=conn.QueryRow(ctx,"SELECT clock_timestamp()").Scan(&now);e!=nil{return 0,e}
 if !fixtureNow.IsZero(){now=fixtureNow}
 now=now.UTC()
 ready,e:=provisionedHorizon(ctx,conn,spaces,fastSpace,"conntrack",now,aheadDays);if e!=nil{return 0,e};if ready{return 0,nil}
 created:=0
 for i:=0;i<=aheadDays;i++{
  if e:=ctx.Err();e!=nil{return created,e}
  ok,e:=provisionConntrackDay(ctx,conn,spaces,fastSpace,now.AddDate(0,0,i))
  if e!=nil{return created,e}
  if ok{created++}
 }
 return created,nil
}

func provisionConntrackDay(ctx context.Context,conn *pgx.Conn,spaces map[string]Tier,fastSpace string,at time.Time)(bool,error){
 tx,e:=conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.ReadCommitted});if e!=nil{return false,e}
 defer tx.Rollback(context.Background())
 for _,q:=range []string{"SET LOCAL timezone='UTC'","SET LOCAL datestyle='ISO, YMD'","SET LOCAL search_path=pg_catalog,pg_temp","SET LOCAL lock_timeout='2s'","SET LOCAL statement_timeout='60s'"}{
  if _,e=tx.Exec(ctx,q);e!=nil{return false,e}
 }
 var db string
 var exists bool
 if e=tx.QueryRow(ctx,"SELECT current_database(), EXISTS(SELECT 1 FROM pg_tablespace WHERE spcname=$1)",fastSpace).Scan(&db,&exists);e!=nil{return false,e}
 if db!="pathfinder_c1_clone"||!exists{return false,errors.New("authorized development clone and configured FAST tablespace required")}
 var stream string
 if e=tx.QueryRow(ctx,"SELECT stream FROM pathfinder.sensor_retention_floor WHERE stream='conntrack' FOR UPDATE").Scan(&stream);e!=nil{return false,e}
 if _,e=tx.Exec(ctx,"LOCK TABLE ONLY pathfinder.sensor_conntrack_event IN SHARE UPDATE EXCLUSIVE MODE");e!=nil{return false,e}
 var unsafe bool
 if e=tx.QueryRow(ctx,`SELECT EXISTS(SELECT 1 FROM pg_inherits i JOIN pg_class c ON c.oid=i.inhrelid
 WHERE i.inhparent='pathfinder.sensor_conntrack_event'::regclass AND
 (c.relkind<>'r' OR c.relnamespace<>'pathfinder'::regnamespace OR i.inhdetachpending OR
 (pg_get_expr(c.relpartbound,c.oid)<>'DEFAULT' AND pg_get_expr(c.relpartbound,c.oid) !~ $re$^FOR VALUES FROM \('[^']+'\) TO \('[^']+'\)$re$)))`).Scan(&unsafe);e!=nil{return false,e}
 if unsafe{return false,errors.New("unsupported conntrack partition topology")}
 inv,e:=inspectPlacement(ctx,tx,spaces,maxRetentionLeaves);if e!=nil{return false,e}
 var offset time.Duration
 found:=false
 for _,g:=range inv.Candidates{
  if g.Family!="conntrack"{continue}
  if !g.PlacementOK||g.End.Sub(g.Start)!=24*time.Hour{return false,errors.New("unsupported conntrack partition alignment or placement")}
  midnight:=time.Date(g.Start.Year(),g.Start.Month(),g.Start.Day(),0,0,0,0,time.UTC)
  o:=g.Start.Sub(midnight)
  if found&&offset!=o{return false,errors.New("mixed conntrack UTC alignment requires explicit migration")}
  offset=o;found=true
 }
 if !found{return false,errors.New("no existing conntrack alignment anchor")}
 at=at.UTC()
 day:=time.Date(at.Year(),at.Month(),at.Day(),0,0,0,0,time.UTC).Add(offset)
 if at.Before(day){day=day.AddDate(0,0,-1)}
 end:=day.AddDate(0,0,1)
 var admitted bool
 if e=tx.QueryRow(ctx,"SELECT admitted_from <= $1 FROM pathfinder.sensor_retention_floor WHERE stream='conntrack'",day).Scan(&admitted);e!=nil{return false,e}
 if !admitted{return false,errors.New("refusing to provision below conntrack admission floor")}
 for _,g:=range inv.Candidates{
  if g.Family!="conntrack"||!g.Start.Before(end)||!day.Before(g.End){continue}
  if !g.Start.Equal(day)||!g.End.Equal(end)||g.Tier!=Fast{return false,errors.New("overlapping or non-FAST conntrack cohort")}
  return false,tx.Commit(ctx)
 }
 if e=checkEmptyConntrackDefault(ctx,tx);e!=nil{return false,e}
 if _,e=tx.Exec(ctx,"SELECT set_config('default_tablespace',$1,true)",fastSpace);e!=nil{return false,e}
 var bounds string
 if e=tx.QueryRow(ctx,"SELECT format('FOR VALUES FROM (%L) TO (%L)',$1::timestamptz,$2::timestamptz)",day,end).Scan(&bounds);e!=nil{return false,e}
 leaf:=pgx.Identifier{"pathfinder","sensor_conntrack_event_"+day.Format("20060102")}.Sanitize()
 if _,e=tx.Exec(ctx,"CREATE TABLE "+leaf+" PARTITION OF pathfinder.sensor_conntrack_event "+bounds+" TABLESPACE "+pgx.Identifier{fastSpace}.Sanitize());e!=nil{return false,fmt.Errorf("create conntrack leaf: %w",e)}
 inv,e=inspectPlacement(ctx,tx,spaces,maxRetentionLeaves);if e!=nil{return false,e}
 for _,g:=range inv.Candidates{
  if g.Family=="conntrack"&&g.Start.Equal(day)&&g.End.Equal(end)&&g.PlacementOK&&g.Tier==Fast{
   if e=tx.Commit(ctx);e!=nil{return false,e}
   return true,nil
  }
 }
 return false,errors.New("new conntrack cohort failed placement verification")
}

// Describe the actual catalog-identified DEFAULT in a read-only maintenance
// snapshot. An empty fallback is healthy but is never a dated cohort or
// an expiration candidate. A nonempty fallback must remain visible.
// DDL still independently proves emptiness under exclusive locks.
func conntrackDefaultStatus(ctx context.Context,tx pgx.Tx)(name string,nonempty bool,err error){
 err=tx.QueryRow(ctx,`SELECT c.relname::text FROM pg_inherits i JOIN pg_class c ON c.oid=i.inhrelid
 WHERE i.inhparent='pathfinder.sensor_conntrack_event'::regclass
 AND pg_get_expr(c.relpartbound,c.oid)='DEFAULT'
 AND c.relnamespace='pathfinder'::regnamespace AND c.relkind='r' AND NOT i.inhdetachpending`).Scan(&name)
 if errors.Is(err,pgx.ErrNoRows){return "",false,nil}
 if err!=nil{return "",false,err}
 err=tx.QueryRow(ctx,"SELECT EXISTS(SELECT 1 FROM ONLY "+pgx.Identifier{"pathfinder",name}.Sanitize()+")").Scan(&nonempty)
 return name,nonempty,err
}

func unclassifiedWarnings(names []string,defaultName string,nonempty bool)[]string{
 var blocked []string
 for _,name:=range names{
  if defaultName!=""&&name==defaultName{
   if nonempty{blocked=append(blocked,name+": nonempty conntrack DEFAULT requires reconciliation")}
   continue
  }
  blocked=append(blocked,name+": unclassified partition")
 }
 return blocked
}
