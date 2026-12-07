package retention

import (
 "context"
 "errors"
 "fmt"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/jackc/pgx/v5"
)

// ExpireRequest identifies the oldest observation or conntrack cohort by its actual
// bounds. A nonempty conntrack DEFAULT blocks expiration. Identity/health
// require their own accepted retention layout before expiration.
type ExpireRequest struct {
 Family string
 Start,End time.Time
}

// Expire removes one verified oldest observation or conntrack cohort and advances its
// durable admission floor in the same transaction. This development
// operation is not scheduled or enabled by installation. Receiver handling
// of rejected late batches, rollback retirement and native acceptance must
// be complete before operational activation.
func Expire(ctx context.Context,conn *pgx.Conn,ready string,p Policy,spaces map[string]Tier,r ExpireRequest,batchLimit int)error{
 return expireAt(ctx,conn,ready,p,spaces,r,batchLimit,time.Time{})
}

func expireAt(ctx context.Context,conn *pgx.Conn,ready string,p Policy,spaces map[string]Tier,r ExpireRequest,batchLimit int,fixtureNow time.Time)error{
 if ctx==nil||conn==nil||(r.Family!="observations"&&r.Family!="conntrack")||r.Start.IsZero()||!r.Start.Before(r.End)||batchLimit<1||batchLimit>10000{
  return errors.New("invalid expiration request")
 }
 if _,ok:=ctx.Deadline();!ok{return errors.New("bounded maintenance context required")}
 if e:=p.Validate();e!=nil{return e}
 if !p.ColdExpirationEnabled{return errors.New("expiration disabled")}
 tx,e:=conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.ReadCommitted});if e!=nil{return e}
 defer tx.Rollback(context.Background())
 for _,q:=range []string{"SET LOCAL timezone='UTC'","SET LOCAL datestyle='ISO, YMD'","SET LOCAL search_path=pg_catalog,pg_temp","SET LOCAL lock_timeout='2s'","SET LOCAL statement_timeout='5min'"}{
  if _,e=tx.Exec(ctx,q);e!=nil{return e}
 }
 var db string
 var guard,previous bool
 if e=tx.QueryRow(ctx,`SELECT current_database(),
 EXISTS(SELECT 1 FROM pg_trigger WHERE tgrelid='pathfinder.sensor_batch'::regclass AND tgname='sensor_batch_retention_admission' AND tgenabled IN ('O','A') AND tgfoid='pathfinder.check_sensor_retention_admission()'::regprocedure),
 EXISTS(SELECT 1 FROM pg_namespace WHERE nspname IN ('pathfinder_retention_previous','pathfinder_retention_stage'))`).Scan(&db,&guard,&previous);e!=nil{return e}
 if db!="pathfinder_c1_clone"||!guard{return errors.New("authorized development clone and admission fence required")}
 if previous{return errors.New("retire migration rollback and staging copies before enabling expiration")}
 // Do not advance past any still retained earlier cohort. Hold A's stream
 // fence first, then the same canonical relation locks through commit.
 stream:=sensoringest.Stream(r.Family)
 root:="sensor_observation"
 parents:=[]string{root,"sensor_dns_question","sensor_dns_record","sensor_enrichment_name"}
 if stream==sensoringest.Conntrack{root="sensor_conntrack_event";parents=[]string{root}}
 if stream==sensoringest.Observations{if e=lockObservationMaintenance(ctx,tx);e!=nil{return e}}
 var lockedStream string
 if e=tx.QueryRow(ctx,"SELECT stream FROM pathfinder.sensor_retention_floor WHERE stream=$1 FOR UPDATE",r.Family).Scan(&lockedStream);e!=nil{return e}
 if stream==sensoringest.Observations{
  roster,_,err:=controlInventoryRoster(ctx,tx,maxRetentionLeaves);if err!=nil{return err}
  // Conntrack is a separate stream; lock only observation parents.
  parents=parents[:0]
  for _,n:=range roster{if n!="sensor_conntrack_event"{parents=append(parents,n)}}
 }
 for _,parent:=range parents{
  if _,e=tx.Exec(ctx,"LOCK TABLE ONLY "+pgx.Identifier{"pathfinder",parent}.Sanitize()+" IN ACCESS EXCLUSIVE MODE");e!=nil{return e}
 }
 var now time.Time
 if e=tx.QueryRow(ctx,"SELECT clock_timestamp()").Scan(&now);e!=nil{return e}
 if !fixtureNow.IsZero(){now=fixtureNow}
 c,e:=p.At(now);if e!=nil{return e}
 dest,e:=c.ClosedCohortTier(r.Start,r.End,true);if e!=nil{return e}
 if dest!=Expired{return errors.New("cohort has not reached expiration cutoff")}
 var unsafe bool
 // Reject nested, detached-pending and noncanonical partitions. The legacy
 // conntrack DEFAULT is permitted only after proving it empty under lock.
 if e=tx.QueryRow(ctx,`SELECT EXISTS(
 SELECT 1 FROM pg_inherits i JOIN pg_class p ON p.oid=i.inhparent
 JOIN pg_class c ON c.oid=i.inhrelid JOIN pg_namespace n ON n.oid=p.relnamespace
 WHERE n.nspname='pathfinder' AND p.relname::text=ANY($1::text[])
 AND (c.relkind<>'r' OR c.relnamespace<>p.relnamespace OR i.inhdetachpending
 OR (pg_get_expr(c.relpartbound,c.oid) !~ $re$^FOR VALUES FROM \('[^']+'\) TO \('[^']+'\)$re$ AND NOT ($2 AND pg_get_expr(c.relpartbound,c.oid)='DEFAULT'))))`,parents,stream==sensoringest.Conntrack).Scan(&unsafe);e!=nil{return e}
 if unsafe{return errors.New("unclassified partition blocks expiration")}
 if stream==sensoringest.Conntrack{if e=checkEmptyConntrackDefault(ctx,tx);e!=nil{return e}}
 inv,e:=inspectPlacement(ctx,tx,spaces,maxRetentionLeaves);if e!=nil{return e}
 var g *Candidate
 for i:=range inv.Candidates{
  v:=&inv.Candidates[i]
  if v.Family!=r.Family{continue}
  if v.Start.Before(r.Start){return fmt.Errorf("older %s cohort must expire first",map[string]string{"observations":"observation","conntrack":"conntrack"}[r.Family])}
  if v.Start.Equal(r.Start)&&v.End.Equal(r.End){g=v}
 }
 if g==nil{return errors.New("expiration cohort not found")}
 if !g.PlacementOK{return errors.New("incomplete observation cohort")}
 var advances bool
 if e=tx.QueryRow(ctx,"SELECT admitted_from <= $1 FROM pathfinder.sensor_retention_floor WHERE stream=$2",r.Start.UTC(),r.Family).Scan(&advances);e!=nil{return e}
 if !advances{return errors.New("cohort is below or overlaps current admission floor")}
 for _,name:=range g.Members{
  if _,e=tx.Exec(ctx,"LOCK TABLE ONLY "+pgx.Identifier{"pathfinder",name}.Sanitize()+" IN ACCESS EXCLUSIVE MODE");e!=nil{return e}
 }
 batch,e:=CheckRangeBatches(ctx,tx,ready,stream,r.Start,r.End,batchLimit);if e!=nil{return e}
 if !batch.Complete||batch.Pending!=0{return errors.New("cohort batch verification incomplete")}
 // No intersecting batch is not itself proof of emptiness. Prove all
 // four actual leaves empty in this special case, with locks held.
 if batch.Checked==0{
  for _,name:=range g.Members{
   var nonempty bool
   if e=tx.QueryRow(ctx,"SELECT EXISTS(SELECT 1 FROM ONLY "+pgx.Identifier{"pathfinder",name}.Sanitize()+")").Scan(&nonempty);e!=nil{return e}
   if nonempty{return errors.New("nonempty cohort lacks verified batch metadata")}
  }
 }else if !batch.Verified{return errors.New("cohort batch verification incomplete")}
 if stream==sensoringest.Observations{if e=expireCorrelationDay(ctx,tx,r.Start.UTC(),r.End.UTC());e!=nil{return e}}
 // Parent-level foreign keys are retained. Drop children first, then
 // detach the parent using PostgreSQL's FK-aware partition machinery.
 var observation string
 controls:=map[string]bool{}
 for _,n:=range sensorsor.CandidateControlCopyOrder{controls[n]=true}
 controlLeaves:=[]string{}
 controlSet:=map[string]bool{}
 for _,name:=range g.Members{
  var parent string
  if e=tx.QueryRow(ctx,`SELECT p.relname::text FROM pg_inherits i JOIN pg_class p ON p.oid=i.inhparent WHERE i.inhrelid=$1::text::regclass`,pgx.Identifier{"pathfinder",name}.Sanitize()).Scan(&parent);e!=nil{return e}
  if controls[parent]{controlLeaves=append(controlLeaves,name);controlSet[name]=true}
  if parent==root{
   if observation!=""{return errors.New("ambiguous observation leaf")}
   observation=name
  }
 }
 if observation==""{return errors.New("observation leaf missing")}
 if stream==sensoringest.Observations{
  if e=dropControlDay(ctx,tx,r.Start.UTC(),controlLeaves);e!=nil{return e}
 }
 for _,name:=range g.Members{
  if name==observation||controlSet[name]{continue}
  if _,e=tx.Exec(ctx,"DROP TABLE "+pgx.Identifier{"pathfinder",name}.Sanitize()+" RESTRICT");e!=nil{return fmt.Errorf("expire child %s: %w",name,e)}
 }
 leaf:=pgx.Identifier{"pathfinder",observation}.Sanitize()
 if _,e=tx.Exec(ctx,"ALTER TABLE "+pgx.Identifier{"pathfinder",root}.Sanitize()+" DETACH PARTITION "+leaf);e!=nil{return fmt.Errorf("detach expired observation: %w",e)}
 if _,e=tx.Exec(ctx,"DROP TABLE "+leaf+" RESTRICT");e!=nil{return e}
 tag,e:=tx.Exec(ctx,"UPDATE pathfinder.sensor_retention_floor SET admitted_from=$1 WHERE stream=$3 AND admitted_from <= $2",r.End.UTC(),r.Start.UTC(),r.Family);if e!=nil{return e}
 if tag.RowsAffected()!=1{return errors.New("admission floor update failed")}
 after,e:=inspectPlacement(ctx,tx,spaces,maxRetentionLeaves);if e!=nil{return e}
 for _,v:=range after.Candidates{
  if v.Family==r.Family&&v.Start.Before(r.End){return errors.New("expired cohort still present")}
 }
 return tx.Commit(ctx)
}



// Drop the dependency-closed protocol set together, not one table at a
// time: DHCPv6 messages/options deliberately have a cyclic deferred FK.
// RESTRICT remains mandatory. Catalog/manifest checks and leaf locks are
// owned by the enclosing expiration transaction.
func dropControlDay(ctx context.Context,tx pgx.Tx,day time.Time,leaves []string)error{
 var manifest bool
 if e:=tx.QueryRow(ctx,"SELECT to_regclass('pathfinder.sensor_control_cohort') IS NOT NULL").Scan(&manifest);e!=nil{return e}
 if !manifest{if len(leaves)>0{return errors.New("control leaves without manifest")};return nil}
 if len(leaves)>0{
  byParent:=map[string]string{}
  for _,n:=range leaves{
   var p string
   if e:=tx.QueryRow(ctx,"SELECT p.relname::text FROM pg_inherits i JOIN pg_class p ON p.oid=i.inhparent WHERE i.inhrelid=$1::text::regclass",pgx.Identifier{"pathfinder",n}.Sanitize()).Scan(&p);e!=nil{return e}
   if byParent[p]!=""{return errors.New("duplicate control leaf")};byParent[p]=n
  }
  // Only the expiring message leaf owns this cycle edge; dropping it
  // cannot alter constraints on retained cohorts.
  if n:=byParent["sensor_observation_dhcp_v6"];n!=""{
   if _,e:=tx.Exec(ctx,"ALTER TABLE "+pgx.Identifier{"pathfinder",n}.Sanitize()+" DROP CONSTRAINT pf_dhcpv6_relay_parent_local RESTRICT");e!=nil{return e}
  }
  order:=sensorsor.CandidateControlCopyOrder
  for i:=len(order)-1;i>=0;i--{
   p:=order[i];n:=byParent[p];if n==""{continue}
   leaf:=pgx.Identifier{"pathfinder",n}.Sanitize()
   if _,e:=tx.Exec(ctx,"ALTER TABLE "+pgx.Identifier{"pathfinder",p}.Sanitize()+" DETACH PARTITION "+leaf);e!=nil{return fmt.Errorf("detach control %s: %w",n,e)}
   if _,e:=tx.Exec(ctx,"DROP TABLE "+leaf+" RESTRICT");e!=nil{return fmt.Errorf("drop control %s: %w",n,e)}
   delete(byParent,p)
  }
  if len(byParent)!=0{return errors.New("unknown control expiration leaves")}
 }
 tag,e:=tx.Exec(ctx,"DELETE FROM pathfinder.sensor_control_cohort WHERE cohort_day=($1::timestamptz AT TIME ZONE 'UTC')::date",day);if e!=nil{return e}
 if len(leaves)>0&&tag.RowsAffected()!=1{return errors.New("control membership removal mismatch")}
 return nil
}
