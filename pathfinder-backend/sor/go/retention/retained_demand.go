package retention

import(
 "context"
 "errors"
 "time"
 "strings"

 "github.com/jackc/pgx/v5"
 "github.com/jackc/pgx/v5/pgconn"
)
var errRetainedDayExpired=errors.New("expired retained cohort cannot be provisioned")
type retainedDemandCursor struct{at time.Time;batch string}
type retainedDemandOriginal struct{at time.Time;batch,family string;first,last *time.Time;complete bool}
type retainedDemandProgress struct{Examined,Provisioned,Deferred int}
// IsRetainedPartitionMissing recognizes only PostgreSQL's routing error
// for one of the explicit C parents. Arbitrary CHECK violations,
// corruption and other schema errors must not become scheduler deferrals.
func IsRetainedPartitionMissing(e error)bool{
 var x *pgconn.PgError
 if !errors.As(e,&x)||x.Code!="23514"||x.SchemaName!=retainedSchema{return false}
 for _,parents:=range retainedFamilies{for _,p:=range parents{
  if x.TableName==p.name&&strings.HasPrefix(x.Message,"no partition of relation \""+p.name+"\" found for row"){return true}
 }}
 return false
}
// Scan a bounded page of existing A completions. The durable C
// completion is the work boundary, not a second queue. A long-lived
// uncommitted original cannot starve later work. No A evidence scan.
func retainedDemandPass(ctx context.Context,conn *pgx.Conn,o RetainedScheduleOptions,cursor *retainedDemandCursor,fixtureNow time.Time)(retainedDemandProgress,error){
 var result retainedDemandProgress
 if ctx==nil||conn==nil||cursor==nil||o.DemandCandidates<1||o.DemandCandidates>10000||o.DemandProvisions<1||o.DemandProvisions>14{return result,errors.New("invalid retained demand pass")}
 if _,ok:=ctx.Deadline();!ok{return result,errors.New("bounded retained demand context required")}
 var now time.Time
 if e:=conn.QueryRow(ctx,"SELECT clock_timestamp()").Scan(&now);e!=nil{return result,e}
 if !fixtureNow.IsZero(){now=fixtureNow};now=now.UTC()
 cut,e:=o.Policy.At(now);if e!=nil{return result,e}
 at,batch:=cursor.at,cursor.batch
 if at.IsZero(){at=time.Unix(0,0).UTC();batch="00000000-0000-0000-0000-000000000000"}
 rows,e:=conn.Query(ctx,`WITH pending AS MATERIALIZED (
 SELECT batch_id,committed_at FROM pathfinder_a_stage.batch_completion
 WHERE reclaimed_at IS NULL AND (committed_at,batch_id)>($1::timestamptz,$2::uuid)
 ORDER BY committed_at,batch_id LIMIT $3
 )
 SELECT p.committed_at,p.batch_id::text,b.stream,b.first_observed_at,b.last_observed_at,c.batch_id IS NOT NULL
 FROM pending p JOIN pathfinder.sensor_batch b USING(batch_id)
 LEFT JOIN pathfinder_c_retained.batch_completion c USING(batch_id)
 ORDER BY p.committed_at,p.batch_id`,at,batch,o.DemandCandidates)
 if e!=nil{return result,e}
 page:=make([]retainedDemandOriginal,0,o.DemandCandidates)
 for rows.Next(){var item retainedDemandOriginal
  if e=rows.Scan(&item.at,&item.batch,&item.family,&item.first,&item.last,&item.complete);e!=nil{rows.Close();return result,e};page=append(page,item)
 }
 e=rows.Err();rows.Close();if e!=nil{return result,e}
 inventory:=map[string]map[time.Time]bool{}
 for _,item:=range page{
  if e=ctx.Err();e!=nil{return result,e}
  result.Examined++
  if !item.complete{
   if len(retainedFamilies[item.family])==0||item.first==nil||item.last==nil||item.last.Before(*item.first){return result,errors.New("invalid pending retained original range")}
   first:=item.first.UTC().Truncate(24*time.Hour)
   last:=item.last.UTC().Truncate(24*time.Hour)
   // Metadata timestamps use microsecond precision; wire nanoseconds
   // may be rounded at midnight. Never miss the adjacent earlier day.
   if item.first.UTC().Equal(first){first=first.AddDate(0,0,-1);if first.Year()<1970{first=first.AddDate(0,0,1)}}
   // Reject unbounded and future ranges. Do not create any day for
   // a mixed-age original until late disposition is explicitly defined.
   maxDays:=o.Policy.ColdExpirationDays
   if maxDays>365{maxDays=365}
   blocked:=!retainedDayValid(first)||!retainedDayValid(last)||last.After(now.Truncate(24*time.Hour).AddDate(0,0,o.AheadDays))||last.Sub(first)>time.Duration(maxDays)*24*time.Hour
   if !blocked{
    if end:=first.AddDate(0,0,1);!end.After(now){
     tier,x:=cut.ClosedCohortTier(first,end,true);if x!=nil{return result,x};blocked=tier==Expired
    }
   }
   if !blocked{
    if e=conn.QueryRow(ctx,"SELECT EXISTS(SELECT 1 FROM pathfinder_c_retained.expired_day WHERE family=$1 AND cohort_day BETWEEN $2::date AND $3::date)",item.family,first.Format("2006-01-02"),last.Format("2006-01-02")).Scan(&blocked);e!=nil{return result,e}
   }
   if !blocked{
    present,ok:=inventory[item.family]
    if !ok{
     inv,x:=retainedInventory(ctx,conn,o.Spaces,item.family);if x!=nil{return result,x}
     present=map[time.Time]bool{};for _,v:=range inv{present[v.day]=true};inventory[item.family]=present
    }
    for day:=first;!day.After(last);day=day.AddDate(0,0,1){
     if present[day]{continue}
     if result.Provisioned>=o.DemandProvisions{blocked=true;break}
     made,x:=provisionRetainedDay(ctx,conn,o.Spaces,item.family,day,&o.Policy,fixtureNow)
     if errors.Is(x,errRetainedDayExpired){blocked=true;break}
     if x!=nil{return result,x}
     present[day]=true;if made{result.Provisioned++}
    }
   }
   if blocked{result.Deferred++}
  }
  cursor.at=item.at;cursor.batch=item.batch
  if result.Provisioned>=o.DemandProvisions{return result,nil}
 }
 if len(page)<o.DemandCandidates{*cursor=retainedDemandCursor{}}
 return result,nil
}
