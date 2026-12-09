package retention

import(
 "context"
 "errors"
 "sort"
 "strings"
 "time"

 "github.com/jackc/pgx/v5"
 "github.com/jackc/pgx/v5/pgconn"
)

var errRetainedExpirationPending=errors.New("pending admitted original blocks retained expiration")
var retainedMaintenanceFamilies=[]string{"observations","conntrack","identity","health","wifi","bluetooth_classic","bluetooth_le"}

type RetainedScheduleOptions struct{
 Policy Policy
 Spaces map[string]Tier
 AheadDays,MaxProvisions,MaxMoves,MaxExpirations,DictionaryKeys int
 DemandCandidates,DemandProvisions int
 PassTimeout,PollInterval time.Duration
}
type RetainedScheduleProgress struct{
 Family string
 Provisioned,Moved,Expired,Deferred int
 AlreadyColder int // older placement retained after an administrator extends a cutoff
 DictionaryExamined,DictionaryRemoved int64
 DemandExamined,DemandProvisioned,DemandDeferred int
}
func(o RetainedScheduleOptions)validate()error{
 if e:=o.Policy.Validate();e!=nil{return e}
 if _,e:=retainedSpaces(o.Spaces);e!=nil{return e}
 if o.DemandCandidates<0||o.DemandCandidates>10000||o.DemandProvisions<0||o.DemandProvisions>14||(o.DemandCandidates==0)!=(o.DemandProvisions==0){return errors.New("invalid historical demand limits")}
 if o.AheadDays<0||o.AheadDays>14||o.MaxProvisions<1||o.MaxProvisions>14||o.MaxMoves<0||o.MaxMoves>16||o.MaxExpirations<0||o.MaxExpirations>16||o.DictionaryKeys<0||o.DictionaryKeys>10000||o.PassTimeout<=0||o.PassTimeout>5*time.Minute||o.PollInterval<time.Second||o.PollInterval>time.Minute{return errors.New("invalid retained schedule limits")}
 return nil
}
type retainedInventoryDay struct{day time.Time;tier Tier;members int}

// Read only bounded catalog metadata. No scan of retained evidence and
// no exclusive C maintenance lock for already-correct placement.
// Mutating operations independently recheck exact attachment/bounds,
// heap/index placement, policy and the relevant retirement fences.
func retainedInventory(ctx context.Context,conn *pgx.Conn,spaces map[string]Tier,family string)([]retainedInventoryDay,error){
 parents:=retainedFamilies[family];names:=make([]string,0,len(parents))
 for _,p:=range parents{names=append(names,p.name)}
 const maxLeaves=16384
 rows,e:=conn.Query(ctx,`SELECT p.relname::text,l.relname::text,t.spcname::text,
 l.relkind='r' AND l.relpersistence='p' AND l.relnamespace=p.relnamespace
 AND NOT i.inhdetachpending AND pg_get_expr(l.relpartbound,l.oid)<>'DEFAULT'
 FROM pg_inherits i JOIN pg_class p ON p.oid=i.inhparent JOIN pg_class l ON l.oid=i.inhrelid
 JOIN pg_database db ON db.datname=current_database()
 JOIN pg_tablespace t ON t.oid=coalesce(nullif(l.reltablespace,0),db.dattablespace)
 WHERE p.relnamespace='pathfinder_c_retained'::regnamespace AND p.relname::text=ANY($1::text[])
 LIMIT $2`,names,maxLeaves+1)
 if e!=nil{return nil,e};defer rows.Close()
 byDay:=map[time.Time]retainedInventoryDay{}
 count:=0
 for rows.Next(){
  var parent,name,space string;var safe bool
  if e=rows.Scan(&parent,&name,&space,&safe);e!=nil{return nil,e}
  count++;tier:=spaces[space]
  if count>maxLeaves||!safe||tier==""||!strings.HasPrefix(name,parent+"_"){return nil,errors.New("unsupported retained inventory topology")}
  day,e:=time.Parse("20060102",strings.TrimPrefix(name,parent+"_"));if e!=nil||!retainedDayValid(day){return nil,errors.New("invalid retained inventory day")}
  v:=byDay[day];if v.members>0&&v.tier!=tier{return nil,errors.New("mixed retained inventory placement")}
  v.day=day;v.tier=tier;v.members++;byDay[day]=v
 }
 if e=rows.Err();e!=nil{return nil,e}
 out:=make([]retainedInventoryDay,0,len(byDay))
 for _,v:=range byDay{if v.members!=len(parents){return nil,errors.New("partial retained inventory cohort")};out=append(out,v)}
 sort.Slice(out,func(i,j int)bool{return out[i].day.Before(out[j].day)})
 return out,nil
}

// Run one bounded family pass. Only provision current/future horizon;
// historical demand has a separate admission path (not yet activated).
// Expiration backlog may catch up by first moving an overdue FAST/WARM
// cohort to COLD; never drop directly from a younger tier.
func retainedSchedulePass(ctx context.Context,conn *pgx.Conn,o RetainedScheduleOptions,family string,fixtureNow time.Time)(RetainedScheduleProgress,error){
 result:=RetainedScheduleProgress{Family:family}
 if ctx==nil||conn==nil||len(retainedFamilies[family])==0{return result,errors.New("invalid retained maintenance family")}
 if _,ok:=ctx.Deadline();!ok{return result,errors.New("bounded retained schedule context required")}
 if e:=o.validate();e!=nil{return result,e}
 var now time.Time;var safe bool
 if e:=conn.QueryRow(ctx,"SELECT clock_timestamp(),current_database()='pathfinder_c1_clone'").Scan(&now,&safe);e!=nil{return result,e}
 if !safe{return result,errors.New("isolated retained schedule required")}
 if !fixtureNow.IsZero(){now=fixtureNow}
 now=now.UTC();today:=now.Truncate(24*time.Hour)
 cut,e:=o.Policy.At(now);if e!=nil{return result,e}
 inv,e:=retainedInventory(ctx,conn,o.Spaces,family);if e!=nil{return result,e}
 present:=map[time.Time]bool{}
 for _,v:=range inv{present[v.day]=true}
 for i:=0;i<=o.AheadDays&&result.Provisioned<o.MaxProvisions;i++{
  day:=today.AddDate(0,0,i);if present[day]{continue}
  created,e:=ProvisionRetainedDay(ctx,conn,o.Spaces,family,day);if e!=nil{return result,e}
  if created{result.Provisioned++}
 }
 for _,v:=range inv{
  end:=v.day.AddDate(0,0,1);if end.After(now){continue}
  want,e:=cut.ClosedCohortTier(v.day,end,true);if e!=nil{return result,e}
  target:=want;if target==Expired{target=Cold}
  // Extending age windows never forces a costly backward tablespace
  // rewrite. Keep existing colder placement, apply the new expiration
  // threshold, and continue provisioning and processing other cohorts.
  if tierRank(v.tier)>tierRank(target){result.AlreadyColder++;continue}
  if tierRank(v.tier)<tierRank(target){
   if result.Moved>=o.MaxMoves{continue}
   moved,e:=moveRetainedDayAt(ctx,conn,o.Policy,o.Spaces,family,v.day,target,fixtureNow);if e!=nil{return result,e}
   if moved{result.Moved++}
   // Never move and expire the same cohort in one pass.
   continue
  }
  if want==Expired&&result.Expired<o.MaxExpirations{
   expired,e:=expireRetainedDayAt(ctx,conn,o.Policy,o.Spaces,family,v.day,fixtureNow)
   if errors.Is(e,errRetainedExpirationPending){result.Deferred++;continue}
   if e!=nil{return result,e};if expired{result.Expired++}
  }
 }
 if o.DictionaryKeys>0{
  if _,ok:=retainedDictionaries[family];ok{
   gc,e:=ReclaimRetainedDictionary(ctx,conn,family,o.DictionaryKeys);if e!=nil{return result,e}
   result.DictionaryExamined=gc.Examined;result.DictionaryRemoved=gc.Removed
  }
 }
 return result,nil
}

// Explicit independent owner; caller provisions role/connection. The
// loop rotates families even when a lock or deadline defers one pass.
// No permanent queue and no legacy retention mutation.
func RunRetainedSchedule(ctx context.Context,conn *pgx.Conn,o RetainedScheduleOptions,report func(RetainedScheduleProgress))error{
 if ctx==nil||conn==nil{return errors.New("missing retained maintenance connection")}
 if e:=o.validate();e!=nil{return e}
 demand:=retainedDemandCursor{}
 for i:=0;ctx.Err()==nil;i=(i+1)%len(retainedMaintenanceFamilies){
  pass,cancel:=context.WithTimeout(ctx,o.PassTimeout)
  result:=RetainedScheduleProgress{Family:retainedMaintenanceFamilies[i]}
  e:=advanceRetainedCreationFloor(pass,conn,o.Policy,time.Time{})
  if e==nil{result,e=retainedSchedulePass(pass,conn,o,retainedMaintenanceFamilies[i],time.Time{})}
  if e==nil&&o.DemandCandidates>0{
   var p retainedDemandProgress
   p,e=retainedDemandPass(pass,conn,o,&demand,time.Time{})
   result.DemandExamined=p.Examined;result.DemandProvisioned=p.Provisioned;result.DemandDeferred=p.Deferred
  }
  cancel();if report!=nil{report(result)}
  if ctx.Err()!=nil{return nil}
  var pgErr *pgconn.PgError
  retry:=errors.Is(e,context.DeadlineExceeded)||errors.As(e,&pgErr)&&(pgErr.Code=="55P03"||pgErr.Code=="57014")
  if e!=nil&&!retry{return e}
  timer:=time.NewTimer(o.PollInterval)
  select{case <-ctx.Done():timer.Stop();return nil;case <-timer.C:}
 }
 return nil
}
