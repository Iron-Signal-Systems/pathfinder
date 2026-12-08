package retention

import (
 "context"
 "errors"
 "fmt"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/jackc/pgx/v5"
)

// MoveRequest identifies a cohort by actual bounds, never a caller-supplied
// table name. Tablespace mappings must come from trusted configuration.
type MoveRequest struct {
 Family string
 Start,End time.Time
 TargetSpace string
}

// Move relocates a single verified cohort in a transaction. No expiration,
// admission-floor advancement, or raw-data deletion is performed here.
// The operator must provision the dedicated maintenance connection and RO
// receiver mount. A bounded context is mandatory. Only the authorized
// development clone is supported until native acceptance.
func Move(ctx context.Context,conn *pgx.Conn,ready string,p Policy,spaces map[string]Tier,r MoveRequest,batchLimit int)error{
 return moveAt(ctx,conn,ready,p,spaces,r,batchLimit,time.Time{})
}

func moveAt(ctx context.Context,conn *pgx.Conn,ready string,p Policy,spaces map[string]Tier,r MoveRequest,batchLimit int,fixtureNow time.Time)error{
 if ctx==nil||conn==nil||r.Start.IsZero()||!r.Start.Before(r.End)||batchLimit<1||batchLimit>10000{return errors.New("invalid move request")}
 if _,ok:=ctx.Deadline();!ok{return errors.New("bounded maintenance context required")}
 target,ok:=spaces[r.TargetSpace]
 if !ok||(target!=Warm&&target!=Cold){return errors.New("configured warm or cold destination required")}
 if e:=p.Validate();e!=nil{return e}
 var parents []string
 var stream sensoringest.Stream
 switch r.Family{
 case "observations":
  stream=sensoringest.Observations
  parents=[]string{"sensor_observation","sensor_dns_question","sensor_dns_record","sensor_enrichment_name"}
 case "conntrack":
  stream=sensoringest.Conntrack
  parents=[]string{"sensor_conntrack_event"}
 case "wifi","bluetooth":
  stream=sensoringest.Stream(r.Family);parents=[]string{radioParent(r.Family)}
 default:return errors.New("unsupported move family")
 }
 tx,e:=conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.ReadCommitted});if e!=nil{return e}
 defer tx.Rollback(context.Background())
 for _,q:=range []string{"SET LOCAL timezone='UTC'","SET LOCAL datestyle='ISO, YMD'","SET LOCAL search_path=pg_catalog,pg_temp","SET LOCAL lock_timeout='2s'","SET LOCAL statement_timeout='5min'"}{
  if _,e=tx.Exec(ctx,q);e!=nil{return e}
 }
 var db string
 if e=tx.QueryRow(ctx,"SELECT current_database()").Scan(&db);e!=nil{return e}
 if db!="pathfinder_c1_clone"{return errors.New("authorized development clone required")}
 var triggerOK bool
 if e=tx.QueryRow(ctx,`SELECT EXISTS(SELECT 1 FROM pg_trigger WHERE tgrelid='pathfinder.sensor_batch'::regclass AND tgname='sensor_batch_retention_admission' AND tgenabled IN ('O','A') AND tgfoid='pathfinder.check_sensor_retention_admission()'::regprocedure)`).Scan(&triggerOK);e!=nil{return e}
 if !triggerOK{return errors.New("batch admission fence required")}

 // Fence A's original-batch inserts before inspecting current metadata.
 // READ COMMITTED ensures batches committed while waiting for the fence
 // become visible. A shares this lock until its batch transaction commits.
 if stream==sensoringest.Observations{if e=lockObservationMaintenance(ctx,tx);e!=nil{return e}}
 var lockedStream string
 if e=tx.QueryRow(ctx,"SELECT stream FROM pathfinder.sensor_retention_floor WHERE stream=$1 FOR UPDATE",string(stream)).Scan(&lockedStream);e!=nil{return e}
 if stream==sensoringest.Observations{
  roster,_,err:=controlInventoryRoster(ctx,tx,maxRetentionLeaves);if err!=nil{return err}
  // Conntrack is a separate stream; lock only observation parents.
  parents=parents[:0]
  for _,n:=range roster{if n!="sensor_conntrack_event"{parents=append(parents,n)}}
 }
 for _,parent:=range parents{
  if _,e=tx.Exec(ctx,"LOCK TABLE ONLY "+pgx.Identifier{"pathfinder",parent}.Sanitize()+" IN SHARE UPDATE EXCLUSIVE MODE");e!=nil{return e}
 }
 var now time.Time
 if e=tx.QueryRow(ctx,"SELECT clock_timestamp()").Scan(&now);e!=nil{return e}
 if !fixtureNow.IsZero(){now=fixtureNow}
 c,e:=p.At(now);if e!=nil{return e}
 dest,e:=c.ClosedCohortTier(r.Start,r.End,true);if e!=nil{return e}
 if dest!=target{return errors.New("requested destination does not match current retention policy")}
 get:=func()(Candidate,error){
  inv,e:=inspectPlacement(ctx,tx,spaces,maxRetentionLeaves);if e!=nil{return Candidate{},e}
  for _,g:=range inv.Candidates{
   if g.Family==r.Family&&g.Start.Equal(r.Start)&&g.End.Equal(r.End){
    if !g.PlacementOK{return Candidate{},errors.New("incomplete or inconsistent cohort placement")}
    return g,nil
   }
  }
  return Candidate{},errors.New("cohort not found")
 }
 g,e:=get();if e!=nil{return e}
 if g.Tier==target{return nil}
 if tierRank(g.Tier)>=tierRank(target){return errors.New("backward tier movement prohibited")}
 for _,name:=range g.Members{
  if _,e=tx.Exec(ctx,"LOCK TABLE ONLY "+pgx.Identifier{"pathfinder",name}.Sanitize()+" IN ACCESS EXCLUSIVE MODE");e!=nil{return e}
 }
 // Re-read placement after locks, and confirm every intersecting batch.
 locked,e:=get();if e!=nil{return e}
 if locked.Tier!=g.Tier||len(locked.Members)!=len(g.Members){return errors.New("cohort changed during lock acquisition")}
 for i:=range g.Members{if g.Members[i]!=locked.Members[i]{return errors.New("cohort membership changed")}}
 batch,e:=CheckRangeBatches(ctx,tx,ready,stream,r.Start,r.End,batchLimit);if e!=nil{return e}
 if !batch.Complete||batch.Pending!=0{return errors.New("cohort batch verification incomplete")}
 if batch.Checked==0{
  for _,name:=range g.Members{
   var hasRows bool
   if e=tx.QueryRow(ctx,"SELECT EXISTS(SELECT 1 FROM ONLY "+pgx.Identifier{"pathfinder",name}.Sanitize()+")").Scan(&hasRows);e!=nil{return e}
   if hasRows{return errors.New("nonempty cohort lacks verified batch metadata")}
  }
 }else if !batch.Verified{return errors.New("cohort batch verification incomplete")}
 for _,name:=range g.Members{
  if e=moveLeaf(ctx,tx,"pathfinder",name,r.TargetSpace);e!=nil{return e}
 }
 if stream==sensoringest.Observations{
  if e=moveCorrelationDay(ctx,tx,r.Start.UTC(),r.End.UTC(),r.TargetSpace);e!=nil{return e}
 }
 after,e:=get();if e!=nil{return e}
 if after.Tier!=target{return errors.New("post-move placement verification failed")}
 return tx.Commit(ctx)
}

func moveLeaf(ctx context.Context,tx pgx.Tx,schema,name,destination string)error{
  table:=pgx.Identifier{schema,name}.Sanitize()
  space:=pgx.Identifier{destination}.Sanitize()
  rows,e:=tx.Query(ctx,`SELECT n.nspname,c.relname FROM pg_index i JOIN pg_class c ON c.oid=i.indexrelid JOIN pg_namespace n ON n.oid=c.relnamespace WHERE i.indrelid=$1::text::regclass ORDER BY c.oid`,table)
  if e!=nil{return e}
  var indexes []pgx.Identifier
  for rows.Next(){
   var schema,index string
   if e=rows.Scan(&schema,&index);e!=nil{rows.Close();return e}
   indexes=append(indexes,pgx.Identifier{schema,index})
  }
  e=rows.Err();rows.Close();if e!=nil{return e}
  if _,e=tx.Exec(ctx,"ALTER TABLE "+table+" SET TABLESPACE "+space);e!=nil{return fmt.Errorf("move heap %s: %w",name,e)}
  for _,index:=range indexes{
   if _,e=tx.Exec(ctx,"ALTER INDEX "+index.Sanitize()+" SET TABLESPACE "+space);e!=nil{return fmt.Errorf("move index: %w",e)}
  }
 return nil
}
