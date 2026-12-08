package retention

import (
 "context"
 "errors"
 "fmt"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/jackc/pgx/v5"
)

// MoveWirelessCandidate relocates a complete UTC day (all three source
// leaves plus shared hourly evidence) as one transaction. It does not
// delete data or advance a floor. Not wired into live scheduling.
func MoveWirelessCandidate(ctx context.Context,conn *pgx.Conn,ready string,p Policy,spaces map[string]Tier,day time.Time,target string,batchLimit int)error{
 return moveWirelessCandidateAt(ctx,conn,ready,p,spaces,day,target,batchLimit,time.Time{})
}

func wirelessCohort(leaves []wirelessLeaf,day time.Time,spaces map[string]Tier)([]wirelessLeaf,Tier,error){
 var tier Tier
 members:=make([]wirelessLeaf,len(wirelessParents))
 end:=day.AddDate(0,0,1)
 for _,l:=range leaves{
  if !l.start.Before(end)||!day.Before(l.end){continue}
  t,ok:=spaces[l.space]
  if !ok||(t!=Fast&&t!=Warm&&t!=Cold)||l.parent<1||l.parent>len(members)||members[l.parent-1].name!=""||!l.start.Equal(day)||!l.end.Equal(end)||(tier!=""&&tier!=t){
   return nil,"",errors.New("inconsistent wireless cohort bounds or placement")
  }
  tier=t;members[l.parent-1]=l
 }
 for _,l:=range members{if l.name==""{return nil,"",errors.New("incomplete wireless cohort")}}
 // Exact tablespace match, not just a tier label.
 for _,l:=range members{if l.space!=members[0].space{return nil,"",errors.New("wireless cohort spans tablespaces")}}
 return members,tier,nil
}

func moveWirelessCandidateAt(ctx context.Context,conn *pgx.Conn,ready string,p Policy,spaces map[string]Tier,day time.Time,target string,batchLimit int,fixtureNow time.Time)error{
 if ctx==nil||conn==nil||day.IsZero()||!day.Equal(dayStartUTC(day))||batchLimit<1||batchLimit>10000{return errors.New("invalid wireless movement request")}
 if _,ok:=ctx.Deadline();!ok{return errors.New("bounded wireless movement context required")}
 dest:=spaces[target];if dest!=Warm&&dest!=Cold{return errors.New("configured wireless warm or cold destination required")}
 if e:=p.Validate();e!=nil{return e}
 tx,e:=conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.ReadCommitted});if e!=nil{return e}
 defer tx.Rollback(context.Background())
 if e=correlationProvisionSettings(ctx,tx);e!=nil{return e}
 if _,e=tx.Exec(ctx,"SET LOCAL statement_timeout='5min'");e!=nil{return e}
 if e=wirelessProvisionAuthority(ctx,tx,target,day,true);e!=nil{return e}
 // Same floor lock order as provisioning, then fixed parent order.
 for _,parent:=range wirelessParents{
  if _,e=tx.Exec(ctx,"LOCK TABLE ONLY "+pgx.Identifier{parent.schema,parent.name}.Sanitize()+" IN SHARE UPDATE EXCLUSIVE MODE");e!=nil{return e}
 }
 var now time.Time
 if e=tx.QueryRow(ctx,"SELECT clock_timestamp()").Scan(&now);e!=nil{return e}
 if !fixtureNow.IsZero(){now=fixtureNow}
 cut,e:=p.At(now);if e!=nil{return e}
 end:=day.AddDate(0,0,1)
 want,e:=cut.ClosedCohortTier(day,end,true);if e!=nil{return e}
 if want!=dest{return errors.New("wireless movement does not match retention policy")}
 inv,e:=wirelessProvisionInventory(ctx,tx);if e!=nil{return e}
 members,tier,e:=wirelessCohort(inv,day,spaces);if e!=nil{return e}
 if tier==dest&&members[0].space==target{return tx.Commit(ctx)}
 if tierRank(tier)>=tierRank(dest){return errors.New("wireless backward or lateral movement prohibited")}
 for _,l:=range members{
  parent:=wirelessParents[l.parent-1]
  if _,e=tx.Exec(ctx,"LOCK TABLE ONLY "+pgx.Identifier{parent.schema,l.name}.Sanitize()+" IN ACCESS EXCLUSIVE MODE");e!=nil{return e}
 }
 inv,e=wirelessProvisionInventory(ctx,tx);if e!=nil{return e}
 locked,lockedTier,e:=wirelessCohort(inv,day,spaces);if e!=nil{return e}
 if lockedTier!=tier{return errors.New("wireless cohort placement changed")}
 for i,l:=range members{if l!=locked[i]{return errors.New("wireless cohort membership changed")}}
 if e=checkWirelessCohortCoverage(ctx,tx,ready,members,day,end,batchLimit);e!=nil{return e}
 for _,l:=range members{
  parent:=wirelessParents[l.parent-1]
  if e=moveLeaf(ctx,tx,parent.schema,l.name,target);e!=nil{return fmt.Errorf("wireless cohort move: %w",e)}
 }
 inv,e=wirelessProvisionInventory(ctx,tx);if e!=nil{return e}
 after,afterTier,e:=wirelessCohort(inv,day,spaces);if e!=nil{return e}
 if afterTier!=dest||after[0].space!=target{return errors.New("wireless post-move placement mismatch")}
 for i,l:=range members{if l.name!=after[i].name{return errors.New("wireless post-move membership mismatch")}}
 return tx.Commit(ctx)
}

func checkWirelessCohortCoverage(ctx context.Context,tx pgx.Tx,ready string,members []wirelessLeaf,day,end time.Time,batchLimit int)error{
 var e error
 // Reuse existing exact retirement verification. No count inference or
 // movement based merely on an A completion. Limit total checked pins.
 checked:=0
 for _,stream:=range wirelessStreams{
  if checked==batchLimit{return errors.New("wireless cohort batch budget exhausted")}
  status,e:=CheckRangeBatches(ctx,tx,ready,sensoringest.Stream(stream),day,end,batchLimit-checked);if e!=nil{return e}
  if !status.Complete||status.Pending!=0||(status.Checked>0&&!status.Verified){return errors.New("wireless cohort retirement verification incomplete")}
  checked+=status.Checked
 }
 // Reject orphan source evidence even when batch metadata exists.
 // Each leaf is bounded by its day, with the original IDs already pinned.
 for _,l:=range members[:3]{
  parent:=wirelessParents[l.parent-1]
  leaf:=pgx.Identifier{parent.schema,l.name}.Sanitize()
  var bad bool
  q:="SELECT EXISTS(SELECT 1 FROM ONLY "+leaf+" o LEFT JOIN pathfinder.sensor_batch b ON b.batch_id=o.batch_id LEFT JOIN pathfinder_correlation.wireless_batch_coverage c ON c.batch_id=o.batch_id WHERE b.batch_id IS NULL OR b.stream<>o.stream OR b.first_observed_at >= $2::timestamptz + interval '1 microsecond' OR b.last_observed_at < $1 OR c.batch_id IS NULL OR c.source_records<>b.record_count OR c.projection_version<>1)"
  if e=tx.QueryRow(ctx,q,day,end).Scan(&bad);e!=nil{return e}
  if bad{return errors.New("wireless source lacks exact correlation coverage")}
 }
 // Empty metadata is not a proof of an empty derived day.
 if checked==0{
  for _,l:=range members{
   parent:=wirelessParents[l.parent-1];var nonempty bool
   if e=tx.QueryRow(ctx,"SELECT EXISTS(SELECT 1 FROM ONLY "+pgx.Identifier{parent.schema,l.name}.Sanitize()+")").Scan(&nonempty);e!=nil{return e}
   if nonempty{return errors.New("wireless nonempty cohort lacks verified batch metadata")}
  }
 }
 return nil
}
