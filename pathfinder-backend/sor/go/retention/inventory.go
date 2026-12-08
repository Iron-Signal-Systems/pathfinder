package retention

import (
 "context"
 "errors"
 "fmt"
 "sort"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/jackc/pgx/v5"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
)

// Inventory is read-only. Candidates are not executable actions: a durable
// admission fence and a locked recheck are still required for closure.
type Inventory struct {
 Candidates []Candidate
 Unclassified []string
}

type Candidate struct {
 Family string
 Start,End time.Time
 Tier Tier
 Members []string
 PlacementOK bool
 Batches BatchStatus
 BatchCheckPerformed bool
}

type leaf struct {
 parent,name string
 start,end *time.Time
 space string
 aligned bool
}

// Group complete observation/DNS/enrichment ranges by actual PostgreSQL
// bounds, not their names. Conntrack may have different day boundaries.
func groupLeaves(leaves []leaf, spaces map[string]Tier)(Inventory,error){
 return groupLeavesWithControls(leaves,spaces,nil)
}

// Membership is a catalog-backed sparse roster keyed by UTC day. V6
// cohorts use the same four base leaves; V7 adds only declared members.
func groupLeavesWithControls(leaves []leaf,spaces map[string]Tier,control map[time.Time][]string)(Inventory,error){
 var out Inventory
 controlNames:=map[string]bool{}
 for _,n:=range sensorsor.CandidateControlCopyOrder{controlNames[n]=true}
 seen:=map[string]bool{}
 groups:=map[string]*Candidate{}
 members:=map[string]map[string]bool{}
 for _,l:=range leaves{
  if l.name==""||seen[l.name]{return Inventory{},errors.New("duplicate or invalid partition")}
  seen[l.name]=true
  if l.start==nil||l.end==nil||!l.start.Before(*l.end){
   if controlNames[l.parent]{return Inventory{},errors.New("unclassified control partition")}
   out.Unclassified=append(out.Unclassified,l.name);continue
  }
  var family string
  switch l.parent{
  case "sensor_observation","sensor_dns_question","sensor_dns_record","sensor_enrichment_name":family="observations"
  case "sensor_conntrack_event":family="conntrack"
  case "sensor_wifi_bss":family="wifi"
  case "sensor_bluetooth_discovery":family="bluetooth"
  default:if !controlNames[l.parent]||control==nil{return Inventory{},errors.New("unexpected parent")};family="observations"
  }
  lo,hi:=l.start.UTC(),l.end.UTC()
  key:=family+"/"+lo.Format(time.RFC3339Nano)+"/"+hi.Format(time.RFC3339Nano)
  tier,ok:=spaces[l.space]
  if !ok||tierRank(tier)<1||tierRank(tier)>3{tier="";ok=false}
  g:=groups[key]
  if g==nil{
   g=&Candidate{Family:family,Start:lo,End:hi,Tier:tier,PlacementOK:true}
   groups[key]=g;members[key]=map[string]bool{}
  }
  if members[key][l.parent]{return Inventory{},errors.New("duplicate parent range")}
  members[key][l.parent]=true
  g.Members=append(g.Members,l.name)
  g.PlacementOK=g.PlacementOK&&ok&&l.aligned&&tier==g.Tier
 }
 for key,g:=range groups{
  expected:=1
  if g.Family=="observations"{
   expected=4
   if control!=nil{
    if !g.Start.Equal(dayStartUTC(g.Start))||!g.End.Equal(g.Start.AddDate(0,0,1)){return Inventory{},errors.New("non-UTC control cohort range")}
    declared:=control[g.Start]
    actual:=[]string{}
    for _,n:=range sensorsor.CandidateControlCopyOrder{if members[key][n]{actual=append(actual,n)}}
    if _,e:=sensorsor.CandidateControlMissing(declared,actual,nil);e!=nil{return Inventory{},fmt.Errorf("control cohort %s: %w",g.Start,e)}
    expected+=len(declared)
    delete(control,g.Start)
   }
   for _,n:=range []string{"sensor_observation","sensor_dns_question","sensor_dns_record","sensor_enrichment_name"}{g.PlacementOK=g.PlacementOK&&members[key][n]}
  }
  if radioParent(g.Family)!=""{g.PlacementOK=g.PlacementOK&&g.Start.Equal(dayStartUTC(g.Start))&&g.End.Equal(g.Start.AddDate(0,0,1))}
  g.PlacementOK=g.PlacementOK&&len(members[key])==expected
  sort.Strings(g.Members)
  out.Candidates=append(out.Candidates,*g)
 }
 if len(control)!=0{return Inventory{},errors.New("control membership lacks matching base cohort")}
 sort.Slice(out.Candidates,func(i,j int)bool{
  a,b:=out.Candidates[i],out.Candidates[j]
  if !a.End.Equal(b.End){return a.End.Before(b.End)}
  if !a.Start.Equal(b.Start){return a.Start.Before(b.Start)}
  return a.Family<b.Family
 })
 sort.Strings(out.Unclassified)
 return out,nil
}

// Inspect uses one repeatable-read snapshot, bounded catalog reads and
// batch metadata only. It never scans observation rows, moves storage,
// or classifies DEFAULT partitions as safe. Call with a dedicated
// read-only database role and an independently provisioned RO READY mount.
func Inspect(ctx context.Context,conn *pgx.Conn,ready string,c Cutoffs,spaces map[string]Tier,leafLimit,batchLimit int)(Inventory,error){
 if ctx==nil||conn==nil||c.now.IsZero()||leafLimit<1||leafLimit>maxRetentionLeaves||batchLimit<1||batchLimit>10000{
  return Inventory{},errors.New("invalid retention inventory bounds")
 }
 tx,e:=conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.RepeatableRead,AccessMode:pgx.ReadOnly});if e!=nil{return Inventory{},e}
 defer tx.Rollback(context.Background())
 for _,q:=range []string{"SET LOCAL timezone='UTC'","SET LOCAL datestyle='ISO, YMD'","SET LOCAL statement_timeout='15s'","SET LOCAL lock_timeout='2s'"}{
  if _,e=tx.Exec(ctx,q);e!=nil{return Inventory{},e}
 }
 out,e:=inspectPlacement(ctx,tx,spaces,leafLimit)
 if e!=nil{return Inventory{},e}
 for i:=range out.Candidates{
  g:=&out.Candidates[i]
  if !g.PlacementOK||g.End.After(c.FastBefore){continue}
  stream:=sensoringest.Stream(g.Family)
  g.Batches,e=CheckRangeBatches(ctx,tx,ready,stream,g.Start,g.End,batchLimit)
  if e!=nil{return Inventory{},fmt.Errorf("%s cohort %s: %w",g.Family,g.Start,e)}
  g.BatchCheckPerformed=true
 }
 if e=tx.Commit(ctx);e!=nil{return Inventory{},e}
 return out,nil
}

 // inspectPlacement is shared by read-only discovery and locked relocation.
 func inspectPlacement(ctx context.Context,tx pgx.Tx,spaces map[string]Tier,leafLimit int)(Inventory,error){
 parents,control,e:=controlInventoryRoster(ctx,tx,leafLimit);if e!=nil{return Inventory{},e}
 radio,e:=wirelessParents(ctx,tx);if e!=nil{return Inventory{},e};parents=append(parents,radio...)
 rows,e:=tx.Query(ctx,`WITH db AS (SELECT dattablespace FROM pg_database WHERE datname=current_database()),
 leaves AS (
 SELECT p.relname::text parent,c.relname::text name,c.oid,c.reltoastrelid,
 coalesce(nullif(c.reltablespace,0),db.dattablespace) space,
 regexp_match(pg_get_expr(c.relpartbound,c.oid),$re$^FOR VALUES FROM \('([^']+)'\) TO \('([^']+)'\)$re$) bounds
 FROM pg_inherits h JOIN pg_class p ON p.oid=h.inhparent
 JOIN pg_class c ON c.oid=h.inhrelid
 JOIN pg_namespace n ON n.oid=p.relnamespace
 CROSS JOIN db
 WHERE n.nspname='pathfinder' AND p.relname::text=ANY($2::text[])
 AND c.relkind='r' AND c.relnamespace=n.oid
 )
 SELECT l.parent,l.name,l.bounds[1]::timestamptz,l.bounds[2]::timestamptz,t.spcname::text,
 NOT EXISTS(SELECT 1 FROM pg_index i JOIN pg_class x ON x.oid=i.indexrelid
 WHERE i.indrelid IN (l.oid,l.reltoastrelid) AND
 (NOT i.indisvalid OR coalesce(nullif(x.reltablespace,0),db.dattablespace)<>l.space))
 AND NOT EXISTS(SELECT 1 FROM pg_class x WHERE x.oid=l.reltoastrelid AND
 coalesce(nullif(x.reltablespace,0),db.dattablespace)<>l.space)
 FROM leaves l JOIN pg_tablespace t ON t.oid=l.space CROSS JOIN db
 ORDER BY l.parent,l.name LIMIT $1`,leafLimit+1,parents)
 if e!=nil{return Inventory{},e}
 var ls []leaf
 for rows.Next(){
  var l leaf
  if e=rows.Scan(&l.parent,&l.name,&l.start,&l.end,&l.space,&l.aligned);e!=nil{rows.Close();return Inventory{},e}
  ls=append(ls,l)
 }
 e=rows.Err();rows.Close();if e!=nil{return Inventory{},e}
 if len(ls)>leafLimit{return Inventory{},errors.New("partition inventory exceeded bound")}
 out,e:=groupLeavesWithControls(ls,spaces,control);if e!=nil{return Inventory{},e}
 return out,nil
}


const maxRetentionLeaves=8192

func dayStartUTC(t time.Time)time.Time{
 t=t.UTC();return time.Date(t.Year(),t.Month(),t.Day(),0,0,0,0,time.UTC)
}

// A partially installed control schema fails closed. The full known
// roster is checked before accepting manifest membership or placement.
func controlInventoryRoster(ctx context.Context,tx pgx.Tx,limit int)([]string,map[time.Time][]string,error){
 parents:=[]string{"sensor_observation","sensor_dns_question","sensor_dns_record","sensor_enrichment_name","sensor_conntrack_event"}
 var present int
 var manifest bool
 if e:=tx.QueryRow(ctx,`SELECT count(*) FILTER(WHERE c.relname::text=ANY($1::text[]) AND c.relkind='p'),coalesce(bool_or(c.relname='sensor_control_cohort' AND c.relkind='r'),false)
 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='pathfinder'`,sensorsor.CandidateControlCopyOrder).Scan(&present,&manifest);e!=nil{return nil,nil,e}
 if present==0&&!manifest{return parents,nil,nil}
 if present!=len(sensorsor.CandidateControlCopyOrder)||!manifest{return nil,nil,errors.New("incomplete V7 control retention schema")}
 parents=append(parents,sensorsor.CandidateControlCopyOrder...)
 var unsafe bool
 if e:=tx.QueryRow(ctx,`SELECT EXISTS(SELECT 1 FROM pg_inherits h JOIN pg_class p ON p.oid=h.inhparent JOIN pg_class c ON c.oid=h.inhrelid WHERE p.relnamespace='pathfinder'::regnamespace AND p.relname::text=ANY($1::text[]) AND (c.relkind<>'r' OR c.relnamespace<>p.relnamespace OR h.inhdetachpending))`,sensorsor.CandidateControlCopyOrder).Scan(&unsafe);e!=nil{return nil,nil,e}
 if unsafe{return nil,nil,errors.New("unsafe control partition topology")}
 rows,e:=tx.Query(ctx,"SELECT cohort_day::timestamp AT TIME ZONE 'UTC',members FROM pathfinder.sensor_control_cohort ORDER BY cohort_day LIMIT $1",limit+1);if e!=nil{return nil,nil,e}
 defer rows.Close()
 control:=map[time.Time][]string{}
 for rows.Next(){var day time.Time;var members []string;if e=rows.Scan(&day,&members);e!=nil{return nil,nil,e};control[day.UTC()]=members}
 if e=rows.Err();e!=nil{return nil,nil,e}
 if len(control)>limit{return nil,nil,errors.New("control manifest exceeded bound")}
 return parents,control,nil
}
