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
// Expiration is not invoked by this tranche; late-batch disposition and
// migration rollback retirement remain separate activation gates.
type MaintenanceSettings struct {
 Policy Policy
 FastSpace,WarmSpace,ColdSpace string
 AheadDays int
 MaxMovesPerPass int
 BatchLimit int
 CorrelationBatchesPerPass int
}

func(s MaintenanceSettings) spaces()(map[string]Tier,error){
 if e:=s.Policy.Validate();e!=nil{return nil,e}
 if s.FastSpace==""||s.WarmSpace==""||s.ColdSpace==""||
 s.FastSpace==s.WarmSpace||s.FastSpace==s.ColdSpace||s.WarmSpace==s.ColdSpace||
 s.AheadDays<0||s.AheadDays>14||s.MaxMovesPerPass<1||s.MaxMovesPerPass>16||
 s.BatchLimit<1||s.BatchLimit>10000{return nil,errors.New("invalid maintenance settings")}
 return map[string]Tier{s.FastSpace:Fast,s.WarmSpace:Warm,s.ColdSpace:Cold},nil
}

type MaintenanceReport struct{
 Provisioned int
 ConntrackProvisioned int
 Moved []MoveRequest
 Blocked []string
 ExpirationDue int
 CorrelatedBatches int
 Correlation CorrelationReport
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
// Each movement commits separately. Expiration is reported, not executed.
func RunMaintenancePass(ctx context.Context,conn *pgx.Conn,ready string,s MaintenanceSettings)(MaintenanceReport,error){
 var out MaintenanceReport
 spaces,e:=s.spaces();if e!=nil{return out,e}
 if ctx==nil||conn==nil{return out,errors.New("maintenance connection required")}
 if _,ok:=ctx.Deadline();!ok{return out,errors.New("bounded maintenance context required")}
 out.Provisioned,e=ProvisionObservations(ctx,conn,spaces,s.FastSpace,s.AheadDays);if e!=nil{return out,e}
 out.ConntrackProvisioned,e=ProvisionConntrack(ctx,conn,spaces,s.FastSpace,s.AheadDays);if e!=nil{return out,e}
 tx,e:=conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.RepeatableRead,AccessMode:pgx.ReadOnly});if e!=nil{return out,e}
 defer tx.Rollback(context.Background())
 for _,q:=range []string{"SET LOCAL timezone='UTC'","SET LOCAL datestyle='ISO, YMD'","SET LOCAL statement_timeout='15s'","SET LOCAL lock_timeout='2s'"}{
  if _,e=tx.Exec(ctx,q);e!=nil{return out,e}
 }
 var now time.Time
 if e=tx.QueryRow(ctx,"SELECT clock_timestamp()").Scan(&now);e!=nil{return out,e}
 c,e:=s.Policy.At(now);if e!=nil{return out,e}
 inv,e:=inspectPlacement(ctx,tx,spaces,2048);if e!=nil{return out,e}
 if e=tx.Commit(ctx);e!=nil{return out,e}
 if s.CorrelationBatchesPerPass<1||s.CorrelationBatchesPerPass>s.BatchLimit{return out,errors.New("invalid correlation work limit")}
 out.Correlation,out.CorrelatedBatches,e=ProcessCorrelation(ctx,conn,ready,spaces,s.BatchLimit,s.CorrelationBatchesPerPass);if e!=nil{return out,e}
 moves,due,blocked,e:=candidateMoves(c,inv,s);if e!=nil{return out,e}
 out.ExpirationDue=due
 out.Blocked=append(out.Blocked,blocked...)
 for _,name:=range inv.Unclassified{out.Blocked=append(out.Blocked,name+": unclassified partition")}
 // Bound attempts, not just successful moves. Leave time for ingestion.
 for i,r:=range moves{
  if i>=s.MaxMovesPerPass{break}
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
