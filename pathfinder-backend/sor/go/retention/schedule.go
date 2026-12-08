package retention

import (
 "context"
 "errors"
 "fmt"
 "sort"
 "time"

 "github.com/jackc/pgx/v5"
)

// MaintenanceSettings deliberately has no implicit defaults. The outer
// service config must supply the policy and physical tablespace mapping.
// Expiration execution is separately bounded and disabled at zero. Late-batch
// disposition must be accepted before enabling it on a running receiver.
type MaintenanceSettings struct {
 Policy Policy
 FastSpace,WarmSpace,ColdSpace string
 AheadDays int
 MaxMovesPerPass int
 MaxExpirationsPerPass int
 BatchLimit int
 CorrelationBatchesPerPass int
 WirelessState *WirelessMaintenanceState // explicit shared runtime opt-in
}

func(s MaintenanceSettings) spaces()(map[string]Tier,error){
 if e:=s.Policy.Validate();e!=nil{return nil,e}
 if s.FastSpace==""||s.WarmSpace==""||s.ColdSpace==""||
 s.FastSpace==s.WarmSpace||s.FastSpace==s.ColdSpace||s.WarmSpace==s.ColdSpace||
 s.AheadDays<0||s.AheadDays>14||s.MaxMovesPerPass<1||s.MaxMovesPerPass>16||
 s.MaxExpirationsPerPass<0||s.MaxExpirationsPerPass>16||
 s.BatchLimit<1||s.BatchLimit>10000{return nil,errors.New("invalid maintenance settings")}
 return map[string]Tier{s.FastSpace:Fast,s.WarmSpace:Warm,s.ColdSpace:Cold},nil
}

type MaintenanceReport struct{
 Provisioned int
 ConntrackProvisioned int
 ConntrackDefault string // absent, empty, or nonempty; not an expiration cohort
 ControlProvisioned bool
 Moved []MoveRequest
 Blocked []string
 ExpirationDue int
 Expired []ExpireRequest
 ExpiredSnapshots []SnapshotExpiryReport
 CorrelatedBatches int
 Correlation CorrelationReport
 Wireless *WirelessMaintenanceReport `json:",omitempty"`
}

// candidateMoves uses only catalog placement and age. Receipt checks are
// done once, in the selected mover's locked transaction, not for every
// historical partition during each scheduler tick.
func candidateMoves(c Cutoffs,inv Inventory,s MaintenanceSettings)([]MoveRequest,int,[]string,error){
 if _,e:=s.spaces();e!=nil{return nil,0,nil,e}
 if c.now.IsZero(){return nil,0,nil,errors.New("missing maintenance evaluation time")}
 var moves []MoveRequest
 var expiry int
 var blocked []string
 for _,g:=range inv.Candidates{
  if g.End.After(c.FastBefore){continue}
  if !g.PlacementOK{
   blocked=append(blocked,fmt.Sprintf("%s %s: inconsistent placement",g.Family,g.Start.Format(time.RFC3339)))
   continue
  }
  dest,e:=c.ClosedCohortTier(g.Start,g.End,true);if e!=nil{return nil,0,nil,e}
  if dest==Expired{expiry++;continue}
  if tierRank(dest)<=tierRank(g.Tier){continue}
  var space string
  switch dest{case Warm:space=s.WarmSpace;case Cold:space=s.ColdSpace;default:continue}
  moves=append(moves,MoveRequest{Family:g.Family,Start:g.Start,End:g.End,TargetSpace:space})
 }
 sort.Slice(moves,func(i,j int)bool{
  a,b:=moves[i],moves[j]
  if !a.End.Equal(b.End){return a.End.Before(b.End)}
  if !a.Start.Equal(b.Start){return a.Start.Before(b.Start)}
  return a.Family<b.Family
 })
 sort.Strings(blocked)
 return moves,expiry,blocked,nil
}

// RunMaintenancePass is a synchronous, bounded development entry point.
// No additional service or database is required. A future scheduler may
// invoke it periodically using a dedicated maintenance connection.
// Every movement and expiration commits separately. Zero expiration work
// preserves report-only behavior.
func RunMaintenancePass(ctx context.Context,conn *pgx.Conn,ready string,s MaintenanceSettings)(MaintenanceReport,error){
 var out MaintenanceReport
 spaces,e:=s.spaces();if e!=nil{return out,e}
 if ctx==nil||conn==nil{return out,errors.New("maintenance connection required")}
 if _,ok:=ctx.Deadline();!ok{return out,errors.New("bounded maintenance context required")}
 out.Provisioned,e=ProvisionObservations(ctx,conn,spaces,s.FastSpace,s.AheadDays);if e!=nil{return out,e}
 out.ConntrackProvisioned,e=ProvisionConntrack(ctx,conn,spaces,s.FastSpace,s.AheadDays);if e!=nil{return out,e}
 out.ControlProvisioned,e=processControlDemand(ctx,conn,spaces);if e!=nil{return out,e}
 tx,e:=conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.RepeatableRead,AccessMode:pgx.ReadOnly});if e!=nil{return out,e}
 defer tx.Rollback(context.Background())
 for _,q:=range []string{"SET LOCAL timezone='UTC'","SET LOCAL datestyle='ISO, YMD'","SET LOCAL statement_timeout='15s'","SET LOCAL lock_timeout='2s'"}{
  if _,e=tx.Exec(ctx,q);e!=nil{return out,e}
 }
 var now time.Time
 if e=tx.QueryRow(ctx,"SELECT clock_timestamp()").Scan(&now);e!=nil{return out,e}
 c,e:=s.Policy.At(now);if e!=nil{return out,e}
 inv,e:=inspectPlacement(ctx,tx,spaces,maxRetentionLeaves);if e!=nil{return out,e}
 defaultName,nonempty,e:=conntrackDefaultStatus(ctx,tx);if e!=nil{return out,e}
 out.ConntrackDefault="absent"
 if defaultName!=""{out.ConntrackDefault="empty";if nonempty{out.ConntrackDefault="nonempty"}}
 if e=tx.Commit(ctx);e!=nil{return out,e}
 if s.CorrelationBatchesPerPass<1||s.CorrelationBatchesPerPass>s.BatchLimit{return out,errors.New("invalid correlation work limit")}
 // Share the configured total budgets, not a second independent budget.
 // Alternate the odd slot so even a limit of one cannot starve wireless.
 wiredCorrelation,wiredMoves,wiredExpiry:=s.CorrelationBatchesPerPass,s.MaxMovesPerPass,s.MaxExpirationsPerPass
 if s.WirelessState!=nil{
  wiredCorrelation=sharedWiredBudget(wiredCorrelation,s.WirelessState.turn)
  wiredMoves=sharedWiredBudget(wiredMoves,s.WirelessState.turn)
  wiredExpiry=sharedWiredBudget(wiredExpiry,s.WirelessState.turn)
  wr,x:=runWirelessPass(ctx,conn,ready,s,s.WirelessState,false,s.CorrelationBatchesPerPass-wiredCorrelation,s.MaxMovesPerPass-wiredMoves,s.MaxExpirationsPerPass-wiredExpiry)
  out.Wireless=&wr
  s.WirelessState.turn=!s.WirelessState.turn
  if x!=nil{return out,x}
 }
 if wiredCorrelation>0{out.Correlation,out.CorrelatedBatches,e=ProcessCorrelation(ctx,conn,ready,spaces,s.BatchLimit,wiredCorrelation);if e!=nil{return out,e}}
 moves,due,blocked,e:=candidateMoves(c,inv,s);if e!=nil{return out,e}
 out.ExpirationDue=due
 out.Blocked=append(out.Blocked,blocked...)
 out.Blocked=append(out.Blocked,unclassifiedWarnings(inv.Unclassified,defaultName,nonempty)...)
 wiredSettings:=s;wiredSettings.MaxExpirationsPerPass=wiredExpiry
 if e=runScheduledExpirations(ctx,conn,ready,wiredSettings,spaces,c,inv,&out,time.Time{});e!=nil{return out,e}
 // Bound attempts, not just successful moves. Leave time for ingestion.
 for i,r:=range moves{
  if i>=wiredMoves{break}
  if e=ctx.Err();e!=nil{return out,e}
  if e=Move(ctx,conn,ready,s.Policy,spaces,r,s.BatchLimit);e!=nil{
   out.Blocked=append(out.Blocked,fmt.Sprintf("%s %s: %v",r.Family,r.Start.Format(time.RFC3339),e))
   // Stop on a failed transaction rather than silently proceeding after
   // an unknown integrity, connection or placement failure.
   return out,e
  }
  out.Moved=append(out.Moved,r)
 }
 return out,nil
}

// oldestPartitionExpirations returns at most one oldest range per stream.
// Never skip an older invalid cohort to advance the admission floor.
func oldestPartitionExpirations(c Cutoffs,inv Inventory)[]ExpireRequest{
 oldest:=map[string]Candidate{}
 for _,g:=range inv.Candidates{
  if g.Family!="observations"&&g.Family!="conntrack"{continue}
  prior,ok:=oldest[g.Family];if !ok||g.Start.Before(prior.Start){oldest[g.Family]=g}
 }
 var out []ExpireRequest
 if !c.ExpirationEnabled{return out}
 for _,g:=range oldest{
  if g.PlacementOK&&g.Start.Before(g.End)&&!g.End.After(c.ColdBefore){out=append(out,ExpireRequest{Family:g.Family,Start:g.Start,End:g.End})}
 }
 sortExpirationRequests(out)
 return out
}
func sortExpirationRequests(out []ExpireRequest){
 sort.Slice(out,func(i,j int)bool{if !out[i].End.Equal(out[j].End){return out[i].End.Before(out[j].End)};return out[i].Family<out[j].Family})
}
func expirationRequests(ctx context.Context,conn *pgx.Conn,c Cutoffs,inv Inventory)([]ExpireRequest,error){
 out:=oldestPartitionExpirations(c,inv)
 if !c.ExpirationEnabled{return out,nil}
 for _,v:=range []struct{family,table string}{{"identity","sensor_identity_snapshot"},{"health","sensor_health"}}{
  var first *time.Time
  if e:=conn.QueryRow(ctx,"SELECT min(observed_at) FROM "+pgx.Identifier{"pathfinder",v.table}.Sanitize()+" WHERE observed_at < $1",c.ColdBefore).Scan(&first);e!=nil{return nil,e}
  if first==nil{continue}
  utc:=first.UTC();start:=time.Date(utc.Year(),utc.Month(),utc.Day(),0,0,0,0,time.UTC);end:=start.AddDate(0,0,1)
  if !end.After(c.ColdBefore){out=append(out,ExpireRequest{Family:v.family,Start:start,End:end})}
 }
 sortExpirationRequests(out)
 return out,nil
}

// runScheduledExpirations uses the same locked executors as manual expiry.
// fixtureNow is only used in disposable database tests; live uses DB time.
func runScheduledExpirations(ctx context.Context,conn *pgx.Conn,ready string,s MaintenanceSettings,spaces map[string]Tier,c Cutoffs,inv Inventory,out *MaintenanceReport,fixtureNow time.Time)error{
 if s.MaxExpirationsPerPass==0||!c.ExpirationEnabled{return nil}
 if s.MaxExpirationsPerPass<0||s.MaxExpirationsPerPass>16{return errors.New("invalid expiration work limit")}
 requests,e:=expirationRequests(ctx,conn,c,inv);if e!=nil{return e}
 for i,r:=range requests{
  if i>=s.MaxExpirationsPerPass{break}
  if e=ctx.Err();e!=nil{return e}
  switch r.Family{
  case "identity","health":
   var report SnapshotExpiryReport
   report,e=expireSnapshotsAt(ctx,conn,ready,s.Policy,r,s.BatchLimit,100000,fixtureNow)
   if e==nil{out.ExpiredSnapshots=append(out.ExpiredSnapshots,report)}
  default:e=expireAt(ctx,conn,ready,s.Policy,spaces,r,s.BatchLimit,fixtureNow)
  }
  if e!=nil{out.Blocked=append(out.Blocked,fmt.Sprintf("expire %s %s: %v",r.Family,r.Start.Format(time.RFC3339),e));return e}
  out.Expired=append(out.Expired,r)
 }
 return nil
}

func sharedWiredBudget(total int,wirelessFirst bool)int{if wirelessFirst{return total/2};return total-total/2}
