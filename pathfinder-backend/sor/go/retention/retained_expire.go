package retention

import(
 "context"
 "errors"
 "fmt"
 "time"
 "github.com/jackc/pgx/v5"
)

// ExpireRetainedDay drops a single fully eligible C day. Unlike legacy
// expiration, only retained C partitions are affected. Tombstone and
// physical reclamation are atomic. Late/mixed originals stay blocked
// for explicit disposition; they never receive fabricated completion.
func ExpireRetainedDay(ctx context.Context,conn *pgx.Conn,p Policy,spaces map[string]Tier,family string,day time.Time)(bool,error){
 return expireRetainedDayAt(ctx,conn,p,spaces,family,day,time.Time{})
}
func expireRetainedDayAt(ctx context.Context,conn *pgx.Conn,p Policy,spaces map[string]Tier,family string,day,fixtureNow time.Time)(bool,error){
 if ctx==nil||conn==nil||!retainedDayValid(day)||len(retainedFamilies[family])==0||!p.ColdExpirationEnabled{return false,errors.New("invalid retained expiration request")}
 if _,ok:=ctx.Deadline();!ok{return false,errors.New("bounded maintenance context required")}
 if _,e:=retainedSpaces(spaces);e!=nil{return false,e}
 day=day.UTC();end:=day.AddDate(0,0,1)
 tx,e:=conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.ReadCommitted});if e!=nil{return false,e};defer tx.Rollback(context.Background())
 if e=retainedSettings(ctx,tx);e!=nil{return false,e}
 var now time.Time
 if e=tx.QueryRow(ctx,"SELECT clock_timestamp()").Scan(&now);e!=nil{return false,e}
 if !fixtureNow.IsZero(){now=fixtureNow}
 cut,e:=p.At(now);if e!=nil{return false,e}
 tier,e:=cut.ClosedCohortTier(day,end,true);if e!=nil||tier!=Expired{return false,errors.New("retained cohort not expiration eligible")}
 var expired bool
 if e=tx.QueryRow(ctx,"SELECT EXISTS(SELECT 1 FROM pathfinder_c_retained.expired_day WHERE family=$1 AND cohort_day=$2::date)",family,day.Format("2006-01-02")).Scan(&expired);e!=nil{return false,e}
 parents:=retainedFamilies[family];names:=make([]string,0,len(parents));placement:=""
 for _,parent:=range parents{
  name,s,e:=retainedLeaf(ctx,tx,parent,day);if e!=nil{return false,e}
  if expired{if s!=""{return false,errors.New("expired cohort unexpectedly exists")};continue}
  if s==""||spaces[s]==""||placement!=""&&placement!=s{return false,errors.New("incomplete retained expiration cohort")}
  placement=s;names=append(names,name)
 }
 if expired{return false,tx.Commit(ctx)}
 // Only COLD cohorts may expire. No implicit skip of movement policy.
 if spaces[placement]!=Cold{return false,errors.New("retained expiration requires COLD cohort")}
 // Known admitted originals overlapping the cohort must have durable
 // C coverage AND completed A cleanup. Unknown bounds block expiration.
 // Late originals arriving after this check cannot write to C because
 // the durable tombstone is checked under the shared maintenance fence.
 var pending bool
 if e=tx.QueryRow(ctx,`SELECT EXISTS(
 SELECT 1 FROM pathfinder.sensor_batch b
 JOIN pathfinder_a_stage.batch_completion a USING(batch_id)
 LEFT JOIN pathfinder_c_retained.batch_completion c USING(batch_id)
 WHERE b.stream=$1 AND (b.first_observed_at IS NULL OR b.last_observed_at IS NULL
 OR (b.first_observed_at<$3::timestamptz AND b.last_observed_at>=$2::timestamptz-interval '1 microsecond'))
 AND (a.reclaimed_at IS NULL OR c.batch_id IS NULL OR c.receipt_proof<>a.receipt_proof OR c.source_records<>a.source_records OR c.contract_sha256<>pathfinder_c_retained.retained_contract()))`,family,day,end).Scan(&pending);e!=nil{return false,e}
 if pending{return false,errors.New("pending admitted original blocks retained expiration")}
 // Lock leaves in canonical order. Drop child leaves first without
 // CASCADE. Parent-level FK dependencies may require explicit detach;
 // if PostgreSQL rejects any drop the entire transaction rolls back.
 for _,name:=range names{if _,e=tx.Exec(ctx,"LOCK TABLE ONLY "+pgx.Identifier{retainedSchema,name}.Sanitize()+" IN ACCESS EXCLUSIVE MODE");e!=nil{return false,e}}
 // DHCPv6 has a deferred reverse relay edge and an immediate option
 // edge. Clear only these two expiring leaves under the existing locks
 // before detaching; no parent constraint is removed. All other
 // evidence is reclaimed by partition DDL, not row-wise deletion.
 if family=="observations"{
  if _,e=tx.Exec(ctx,"SET CONSTRAINTS ALL DEFERRED");e!=nil{return false,e}
  for _,parent:=range []string{"sensor_observation_dhcp_v6_option","sensor_observation_dhcp_v6"}{
   leaf:=pgx.Identifier{retainedSchema,parent+"_"+day.Format("20060102")}.Sanitize()
   if _,e=tx.Exec(ctx,"DELETE FROM ONLY "+leaf);e!=nil{return false,fmt.Errorf("clear expiring DHCPv6 cycle: %w",e)}
  }
  if _,e=tx.Exec(ctx,"SET CONSTRAINTS ALL IMMEDIATE");e!=nil{return false,e}
 }
 // PostgreSQL's detach machinery removes inherited FK dependencies
 // associated with this leaf, without modifying surviving constraints.
 for i:=len(names)-1;i>=0;i--{
  leaf:=pgx.Identifier{retainedSchema,names[i]}.Sanitize()
  parent:=pgx.Identifier{retainedSchema,parents[i].name}.Sanitize()
  if _,e=tx.Exec(ctx,"ALTER TABLE "+parent+" DETACH PARTITION "+leaf);e!=nil{return false,fmt.Errorf("detach retained %s: %w",names[i],e)}
  if _,e=tx.Exec(ctx,"DROP TABLE "+leaf+" RESTRICT");e!=nil{return false,fmt.Errorf("drop retained %s: %w",names[i],e)}
 }
 if _,e=tx.Exec(ctx,"INSERT INTO pathfinder_c_retained.expired_day(family,cohort_day,contract_sha256) VALUES($1,$2::date,pathfinder_c_retained.retained_contract())",family,day.Format("2006-01-02"));e!=nil{return false,e}
 if e=tx.Commit(ctx);e!=nil{return false,e};return true,nil
}
