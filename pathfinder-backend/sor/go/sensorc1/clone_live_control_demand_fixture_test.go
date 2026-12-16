// Direct-table sparse-control demand transaction for disposable SQL regression coverage.
package sensorc1

import(
 "context"
 "errors"
 "sort"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "github.com/jackc/pgx/v5"
)

var errLiveControlPending=errors.New("C1 live: waiting for control partitions")

// A holds the existing shared observation-floor fence in its transaction.
// Cache the immutable membership lookup per UTC day of this original.
// Once any required member is absent, continue proving source bytes but
// stop COPY; rollback the entire original before requesting maintenance.
type liveControlGate struct{
 have map[time.Time]map[string]bool
 missing map[time.Time]map[string]bool
}

func newLiveControlGate()*liveControlGate{
 return &liveControlGate{have:map[time.Time]map[string]bool{},missing:map[time.Time]map[string]bool{}}
}
func(g *liveControlGate)check(ctx context.Context,tx pgx.Tx,e *sensorsor.Evidence)(bool,error){
 wanted,err:=sensorsor.CandidateControlWindowDemand(e);if err!=nil{return false,err}
 for day,names:=range wanted{
  have,ok:=g.have[day]
  if !ok{
   var actual []string
   err=tx.QueryRow(ctx,"SELECT members FROM pathfinder.sensor_control_cohort WHERE cohort_day=($1::timestamptz AT TIME ZONE 'UTC')::date",day).Scan(&actual)
   if err!=nil&&!errors.Is(err,pgx.ErrNoRows){return false,err}
   if _,err=sensorsor.CandidateControlMissing(actual,actual,nil);err!=nil{return false,err}
   have=map[string]bool{};for _,n:=range actual{have[n]=true};g.have[day]=have
  }
  for _,n:=range names{if !have[n]{
   if g.missing[day]==nil{g.missing[day]=map[string]bool{}}
   g.missing[day][n]=true
  }}
 }
 return len(g.missing)==0,nil
}
func(g *liveControlGate)request(ctx context.Context,tx pgx.Tx,conn *pgx.Conn)error{
 if len(g.missing)==0{return nil}
 // The original transaction owns the floor share lock. Release it
 // before the independent bounded demand transaction; never commit
 // partial metadata or any earlier COPY windows on this path.
 if err:=tx.Rollback(ctx);err!=nil{return err}
 days:=make([]time.Time,0,len(g.missing));for day:=range g.missing{days=append(days,day)}
 sort.Slice(days,func(i,j int)bool{return days[i].Before(days[j])})
 demand,err:=conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.ReadCommitted});if err!=nil{return err}
 defer demand.Rollback(context.Background())
 for _,day:=range days{
  names:=[]string{};for n:=range g.missing[day]{names=append(names,n)};sort.Strings(names)
  if _,err=demand.Exec(ctx,"SELECT pathfinder.request_sensor_control_cohort(($1::timestamptz AT TIME ZONE 'UTC')::date,$2::text[])",day,names);err!=nil{return err}
 }
 if err=demand.Commit(ctx);err!=nil{return err}
 return errLiveControlPending
}
