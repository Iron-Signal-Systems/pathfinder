package retention

import (
 "context"
 "errors"
 "time"

 "github.com/jackc/pgx/v5"
)

// ExpireWirelessCandidate expires only the oldest complete four-member
// day, after independent retirement and exact correlation coverage.
// Floors advance atomically with the physical drops. Batch identities,
// completion and coverage remain for replay prevention.
func ExpireWirelessCandidate(ctx context.Context,conn *pgx.Conn,ready string,p Policy,spaces map[string]Tier,day time.Time,batchLimit int)error{
 return expireWirelessCandidateAt(ctx,conn,ready,p,spaces,day,batchLimit,time.Time{})
}
func expireWirelessCandidateAt(ctx context.Context,conn *pgx.Conn,ready string,p Policy,spaces map[string]Tier,day time.Time,batchLimit int,fixtureNow time.Time)error{
 if ctx==nil||conn==nil||day.IsZero()||!day.Equal(dayStartUTC(day))||batchLimit<1||batchLimit>10000||!p.ColdExpirationEnabled{return errors.New("invalid or disabled wireless expiration")}
 if _,ok:=ctx.Deadline();!ok{return errors.New("bounded wireless expiration context required")}
 if e:=p.Validate();e!=nil{return e}
 tx,e:=conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.ReadCommitted});if e!=nil{return e};defer tx.Rollback(context.Background())
 if e=correlationProvisionSettings(ctx,tx);e!=nil{return e}
 if _,e=tx.Exec(ctx,"SET LOCAL statement_timeout='5min'");e!=nil{return e}
 var fast string
 for s,t:=range spaces{if t==Fast{if fast!=""{return errors.New("ambiguous FAST space")};fast=s}}
 if e=wirelessProvisionAuthority(ctx,tx,fast,day,true);e!=nil{return e}
 for _,parent:=range wirelessParents{
  if _,e=tx.Exec(ctx,"LOCK TABLE ONLY "+pgx.Identifier{parent.schema,parent.name}.Sanitize()+" IN ACCESS EXCLUSIVE MODE");e!=nil{return e}
 }
 var now time.Time;if e=tx.QueryRow(ctx,"SELECT clock_timestamp()").Scan(&now);e!=nil{return e}
 if !fixtureNow.IsZero(){now=fixtureNow}
 cut,e:=p.At(now);if e!=nil{return e};end:=day.AddDate(0,0,1)
 tier,e:=cut.ClosedCohortTier(day,end,true);if e!=nil{return e};if tier!=Expired{return errors.New("wireless expiration cutoff not reached")}
 inv,e:=wirelessProvisionInventory(ctx,tx);if e!=nil{return e}
 for _,l:=range inv{if l.start.Before(day){return errors.New("older wireless cohort must expire first")}}
 members,_,e:=wirelessCohort(inv,day,spaces);if e!=nil{return e}
 for _,l:=range members{parent:=wirelessParents[l.parent-1];if _,e=tx.Exec(ctx,"LOCK TABLE ONLY "+pgx.Identifier{parent.schema,l.name}.Sanitize()+" IN ACCESS EXCLUSIVE MODE");e!=nil{return e}}
 if e=checkWirelessCohortCoverage(ctx,tx,ready,members,day,end,batchLimit);e!=nil{return e}
 // Derived day contains all streams. Remove it and source leaves in
 // the same transaction; never drop shared dictionaries here.
 for i:=len(members)-1;i>=0;i--{
  l:=members[i];parent:=wirelessParents[l.parent-1]
  leaf:=pgx.Identifier{parent.schema,l.name}.Sanitize()
  if _,e=tx.Exec(ctx,"ALTER TABLE "+pgx.Identifier{parent.schema,parent.name}.Sanitize()+" DETACH PARTITION "+leaf);e!=nil{return e}
  if _,e=tx.Exec(ctx,"DROP TABLE "+leaf+" RESTRICT");e!=nil{return e}
 }
 tag,e:=tx.Exec(ctx,"UPDATE pathfinder.sensor_retention_floor SET admitted_from=$1 WHERE stream=ANY($2::text[]) AND admitted_from<=$3",end,wirelessStreams,day)
 if e!=nil{return e};if tag.RowsAffected()!=3{return errors.New("wireless floor advance incomplete")}
 after,e:=wirelessProvisionInventory(ctx,tx);if e!=nil{return e}
 for _,l:=range after{if l.start.Before(end){return errors.New("expired wireless cohort still present")}}
 return tx.Commit(ctx)
}

// Reclaim only unreferenced dictionaries. Key locks coordinate with
// A/correlation FK references; cascading typed child deletion is the
// schema's existing behavior. A bounded cursor avoids repeatedly
// starting at the beginning of large live dictionaries.
type WirelessGCState struct{After [5]int64}
type WirelessGCReport struct{Deleted int64;Visited int64}
func ReclaimWirelessCandidate(ctx context.Context,conn *pgx.Conn,state *WirelessGCState,limit int)(WirelessGCReport,error){
 var out WirelessGCReport
 if ctx==nil||conn==nil||state==nil||limit<1||limit>10000{return out,errors.New("invalid wireless dictionary reclamation")}
 if _,ok:=ctx.Deadline();!ok{return out,errors.New("bounded wireless GC context required")}
 tx,e:=conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.ReadCommitted});if e!=nil{return out,e};defer tx.Rollback(context.Background())
 if e=correlationProvisionSettings(ctx,tx);e!=nil{return out,e}
 var db,role string;if e=tx.QueryRow(ctx,"SELECT current_database(),current_user").Scan(&db,&role);e!=nil{return out,e}
 if db!="pathfinder_c1_clone"||role!="postgres"{return out,errors.New("isolated wireless owner required")}
 next:=*state
 specs:=[]struct{dict,key,reference,fk string}{
 {"pathfinder.sensor_wifi_fact","fact_id","pathfinder.sensor_wifi_observation","fact_id"},
 {"pathfinder.sensor_bt_classic_fact","fact_id","pathfinder.sensor_bt_classic_observation","fact_id"},
 {"pathfinder.sensor_ble_fact","fact_id","pathfinder.sensor_ble_observation","fact_id"},
 {"pathfinder_correlation.wireless_relationship","relationship_id","pathfinder_correlation.wireless_hourly_relationship","relationship_id"},
 {"pathfinder_correlation.wireless_security_fact","security_id","pathfinder_correlation.wireless_relationship","security_id"},
 }
 // Limits apply per family; all names are a static compiled roster.
 for i,s:=range specs{
  var last,visited,deleted int64
  q:="WITH scanned AS MATERIALIZED (SELECT d."+s.key+" AS id FROM "+s.dict+" d WHERE d."+s.key+">$1 ORDER BY d."+s.key+" LIMIT $2), locked AS MATERIALIZED (SELECT d."+s.key+" AS id FROM "+s.dict+" d JOIN scanned x ON d."+s.key+"=x.id WHERE NOT EXISTS(SELECT 1 FROM "+s.reference+" r WHERE r."+s.fk+"=d."+s.key+") ORDER BY d."+s.key+" FOR UPDATE OF d SKIP LOCKED), gone AS (DELETE FROM "+s.dict+" d USING locked x WHERE d."+s.key+"=x.id AND NOT EXISTS(SELECT 1 FROM "+s.reference+" r WHERE r."+s.fk+"=d."+s.key+") RETURNING d."+s.key+") SELECT coalesce((SELECT max(id) FROM scanned),0),(SELECT count(*) FROM scanned),(SELECT count(*) FROM gone)"
  if e=tx.QueryRow(ctx,q,next.After[i],limit).Scan(&last,&visited,&deleted);e!=nil{return out,e}
  if visited<int64(limit){next.After[i]=0}else{next.After[i]=last}
  out.Visited+=visited;out.Deleted+=deleted
 }
 if e=tx.Commit(ctx);e!=nil{return WirelessGCReport{},e}
 *state=next;return out,nil
}
