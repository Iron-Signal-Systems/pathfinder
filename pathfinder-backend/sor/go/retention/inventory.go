package retention

import (
 "context"
 "errors"
 "fmt"
 "sort"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/jackc/pgx/v5"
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
 var out Inventory
 seen:=map[string]bool{}
 groups:=map[string]*Candidate{}
 members:=map[string]map[string]bool{}
 for _,l:=range leaves{
  if l.name==""||seen[l.name]{return Inventory{},errors.New("duplicate or invalid partition")}
  seen[l.name]=true
  if l.start==nil||l.end==nil||!l.start.Before(*l.end){
   out.Unclassified=append(out.Unclassified,l.name);continue
  }
  var family string
  switch l.parent{
  case "sensor_observation","sensor_dns_question","sensor_dns_record","sensor_enrichment_name":family="observations"
  case "sensor_conntrack_event":family="conntrack"
  default:return Inventory{},errors.New("unexpected parent")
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
  expected:=1;if g.Family=="observations"{expected=4}
  g.PlacementOK=g.PlacementOK&&len(members[key])==expected
  sort.Strings(g.Members)
  out.Candidates=append(out.Candidates,*g)
 }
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
 if ctx==nil||conn==nil||c.now.IsZero()||leafLimit<1||leafLimit>2048||batchLimit<1||batchLimit>10000{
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
  stream:=sensoringest.Observations;if g.Family=="conntrack"{stream=sensoringest.Conntrack}
  g.Batches,e=CheckRangeBatches(ctx,tx,ready,stream,g.Start,g.End,batchLimit)
  if e!=nil{return Inventory{},fmt.Errorf("%s cohort %s: %w",g.Family,g.Start,e)}
  g.BatchCheckPerformed=true
 }
 if e=tx.Commit(ctx);e!=nil{return Inventory{},e}
 return out,nil
}

 // inspectPlacement is shared by read-only discovery and locked relocation.
 func inspectPlacement(ctx context.Context,tx pgx.Tx,spaces map[string]Tier,leafLimit int)(Inventory,error){
 rows,e:=tx.Query(ctx,`WITH db AS (SELECT dattablespace FROM pg_database WHERE datname=current_database()),
 leaves AS (
 SELECT p.relname::text parent,c.relname::text name,c.oid,c.reltoastrelid,
 coalesce(nullif(c.reltablespace,0),db.dattablespace) space,
 regexp_match(pg_get_expr(c.relpartbound,c.oid),$re$^FOR VALUES FROM \('([^']+)'\) TO \('([^']+)'\)$re$) bounds
 FROM pg_inherits h JOIN pg_class p ON p.oid=h.inhparent
 JOIN pg_class c ON c.oid=h.inhrelid
 JOIN pg_namespace n ON n.oid=p.relnamespace
 CROSS JOIN db
 WHERE n.nspname='pathfinder' AND p.relname IN ('sensor_observation','sensor_dns_question','sensor_dns_record','sensor_enrichment_name','sensor_conntrack_event')
 AND c.relkind='r' AND c.relnamespace=n.oid
 )
 SELECT l.parent,l.name,l.bounds[1]::timestamptz,l.bounds[2]::timestamptz,t.spcname::text,
 NOT EXISTS(SELECT 1 FROM pg_index i JOIN pg_class x ON x.oid=i.indexrelid
 WHERE i.indrelid IN (l.oid,l.reltoastrelid) AND
 (NOT i.indisvalid OR coalesce(nullif(x.reltablespace,0),db.dattablespace)<>l.space))
 AND NOT EXISTS(SELECT 1 FROM pg_class x WHERE x.oid=l.reltoastrelid AND
 coalesce(nullif(x.reltablespace,0),db.dattablespace)<>l.space)
 FROM leaves l JOIN pg_tablespace t ON t.oid=l.space CROSS JOIN db
 ORDER BY l.parent,l.name LIMIT $1`,leafLimit+1)
 if e!=nil{return Inventory{},e}
 var ls []leaf
 for rows.Next(){
  var l leaf
  if e=rows.Scan(&l.parent,&l.name,&l.start,&l.end,&l.space,&l.aligned);e!=nil{rows.Close();return Inventory{},e}
  ls=append(ls,l)
 }
 e=rows.Err();rows.Close();if e!=nil{return Inventory{},e}
 if len(ls)>leafLimit{return Inventory{},errors.New("partition inventory exceeded bound")}
 out,e:=groupLeaves(ls,spaces);if e!=nil{return Inventory{},e}
 return out,nil
}
