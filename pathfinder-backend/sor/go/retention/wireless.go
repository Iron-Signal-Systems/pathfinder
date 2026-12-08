package retention

import(
 "context"
 "errors"
 "fmt"
 "time"
 "github.com/jackc/pgx/v5"
)
func radioParent(stream string)string{
 switch stream{case "wifi":return "sensor_wifi_bss";case "bluetooth":return "sensor_bluetooth_discovery"};return ""
}
// The optional wireless schema must be entirely absent or partitioned
// and accompanied by the demand queue. Never silently ignore a heap.
func wirelessParents(ctx context.Context,tx pgx.Tx)([]string,error){
 var count,partitioned int
 var queue bool
 if e:=tx.QueryRow(ctx,`SELECT count(*),count(*) FILTER(WHERE relkind='p'),
 to_regclass('pathfinder.sensor_wireless_demand') IS NOT NULL FROM pg_class
 WHERE relnamespace='pathfinder'::regnamespace AND relname IN('sensor_wifi_bss','sensor_bluetooth_discovery')`).Scan(&count,&partitioned,&queue);e!=nil{return nil,e}
 if count==0&&!queue{return nil,nil}
 if count!=2||partitioned!=2||!queue{return nil,errors.New("incomplete wireless partition schema")}
 var unsafe bool
 if e:=tx.QueryRow(ctx,`SELECT EXISTS(SELECT 1 FROM pg_inherits h JOIN pg_class p ON p.oid=h.inhparent JOIN pg_class c ON c.oid=h.inhrelid WHERE p.relnamespace='pathfinder'::regnamespace AND p.relname IN('sensor_wifi_bss','sensor_bluetooth_discovery') AND (c.relkind<>'r' OR c.relnamespace<>p.relnamespace OR h.inhdetachpending OR pg_get_expr(c.relpartbound,c.oid)='DEFAULT'))`).Scan(&unsafe);e!=nil{return nil,e}
 if unsafe{return nil,errors.New("unsafe wireless partition topology")}
 return []string{"sensor_wifi_bss","sensor_bluetooth_discovery"},nil
}
// ProvisionWirelessDay is a bounded maintenance operation. It does not
// move an existing leaf, advance a floor, or expire records.
func ProvisionWirelessDay(ctx context.Context,conn *pgx.Conn,spaces map[string]Tier,fastSpace,stream string,day time.Time)(bool,error){
 return provisionWirelessDay(ctx,conn,spaces,fastSpace,stream,day,false)
}
func provisionWirelessDay(ctx context.Context,conn *pgx.Conn,spaces map[string]Tier,fastSpace,stream string,day time.Time,demand bool)(bool,error){
 parent:=radioParent(stream)
 if ctx==nil||conn==nil||parent==""||spaces[fastSpace]!=Fast||day.IsZero()||!day.Equal(dayStartUTC(day)){return false,errors.New("invalid wireless provisioning request")}
 if _,ok:=ctx.Deadline();!ok{return false,errors.New("bounded maintenance context required")}
 day=day.UTC();end:=day.AddDate(0,0,1)
 tx,e:=conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.ReadCommitted});if e!=nil{return false,e}
 defer tx.Rollback(context.Background())
 for _,q:=range []string{"SET LOCAL timezone='UTC'","SET LOCAL datestyle='ISO, YMD'","SET LOCAL search_path=pg_catalog,pg_temp","SET LOCAL lock_timeout='2s'","SET LOCAL statement_timeout='60s'"}{if _,e=tx.Exec(ctx,q);e!=nil{return false,e}}
 var db string;var exists bool
 if e=tx.QueryRow(ctx,"SELECT current_database(),EXISTS(SELECT 1 FROM pg_tablespace WHERE spcname=$1)",fastSpace).Scan(&db,&exists);e!=nil{return false,e}
 if db!="pathfinder_c1_clone"||!exists{return false,errors.New("wireless provision requires isolated clone and FAST")}
 var admitted bool
 if e=tx.QueryRow(ctx,"SELECT admitted_from<=$1 FROM pathfinder.sensor_retention_floor WHERE stream=$2 FOR UPDATE",day,stream).Scan(&admitted);e!=nil{return false,e}
 clear:=func()error{
  if !demand{return nil}
  _,e:=tx.Exec(ctx,"DELETE FROM pathfinder.sensor_wireless_demand WHERE stream=$1 AND cohort_day=($2::timestamptz AT TIME ZONE 'UTC')::date",stream,day)
  return e
 }
 if !admitted{
  if !demand{return false,errors.New("wireless day below admission floor")}
  if e=clear();e!=nil{return false,e};return false,tx.Commit(ctx)
 }
 if _,e=tx.Exec(ctx,"LOCK TABLE ONLY "+pgx.Identifier{"pathfinder",parent}.Sanitize()+" IN SHARE UPDATE EXCLUSIVE MODE");e!=nil{return false,e}
 find:=func()(bool,error){
  inv,e:=inspectPlacement(ctx,tx,spaces,maxRetentionLeaves);if e!=nil{return false,e}
  for _,g:=range inv.Candidates{
   if g.Family!=stream||!g.Start.Before(end)||!day.Before(g.End){continue}
   if !g.PlacementOK||!g.Start.Equal(day)||!g.End.Equal(end){return false,errors.New("wireless partition range or placement conflict")}
   return true,nil
  }
  return false,nil
 }
 found,e:=find();if e!=nil{return false,e}
 if found{if e=clear();e!=nil{return false,e};return false,tx.Commit(ctx)}
 if _,e=tx.Exec(ctx,"SELECT set_config('default_tablespace',$1,true)",fastSpace);e!=nil{return false,e}
 var bounds string
 if e=tx.QueryRow(ctx,"SELECT format('FOR VALUES FROM (%L) TO (%L)',$1::timestamptz,$2::timestamptz)",day,end).Scan(&bounds);e!=nil{return false,e}
 leaf:=parent+"_"+day.Format("20060102")
 if _,e=tx.Exec(ctx,"CREATE TABLE "+pgx.Identifier{"pathfinder",leaf}.Sanitize()+" PARTITION OF "+pgx.Identifier{"pathfinder",parent}.Sanitize()+" "+bounds+" TABLESPACE "+pgx.Identifier{fastSpace}.Sanitize());e!=nil{return false,fmt.Errorf("wireless partition: %w",e)}
 found,e=find();if e!=nil{return false,e};if !found{return false,errors.New("wireless partition placement not confirmed")}
 if e=clear();e!=nil{return false,e}
 if e=tx.Commit(ctx);e!=nil{return false,e}
 return true,nil
}
// Service up to two historical requests per pass, one per radio stream;
// reserve work for the ordinary horizon so a backlog cannot starve it.
func ProvisionWireless(ctx context.Context,conn *pgx.Conn,spaces map[string]Tier,fastSpace string,ahead int)(int,error){
 if ctx==nil||conn==nil||ahead<0||ahead>14{return 0,errors.New("invalid wireless horizon")}
 var installed bool
 if e:=conn.QueryRow(ctx,"SELECT to_regclass('pathfinder.sensor_wireless_demand') IS NOT NULL").Scan(&installed);e!=nil||!installed{return 0,e}
 var now time.Time
 if e:=conn.QueryRow(ctx,"SELECT clock_timestamp()").Scan(&now);e!=nil{return 0,e}
 count:=0
 for _,stream:=range []string{"wifi","bluetooth"}{
  var demand *time.Time
  if e:=conn.QueryRow(ctx,"SELECT min(cohort_day)::timestamp AT TIME ZONE 'UTC' FROM pathfinder.sensor_wireless_demand WHERE stream=$1",stream).Scan(&demand);e!=nil{return count,e}
  if demand!=nil{
   ok,e:=provisionWirelessDay(ctx,conn,spaces,fastSpace,stream,*demand,true);if e!=nil{return count,e};if ok{count++}
  }
 }
 // One catalog snapshot for all already provisioned days; do not take
 // an exclusive stream floor lock every minute when nothing is missing.
 tx,e:=conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.RepeatableRead,AccessMode:pgx.ReadOnly});if e!=nil{return count,e}
 defer tx.Rollback(context.Background())
 if _,e=tx.Exec(ctx,"SET LOCAL timezone='UTC'");e!=nil{return count,e}
 if _,e=tx.Exec(ctx,"SET LOCAL datestyle='ISO, YMD'");e!=nil{return count,e}
 inv,e:=inspectPlacement(ctx,tx,spaces,maxRetentionLeaves);if e!=nil{return count,e}
 if e=tx.Commit(ctx);e!=nil{return count,e}
 for _,stream:=range []string{"wifi","bluetooth"}{
  for i:=0;i<=ahead;i++{
   day:=dayStartUTC(now).AddDate(0,0,i);found:=false
   for _,g:=range inv.Candidates{if g.Family==stream&&g.Start.Equal(day)&&g.End.Equal(day.AddDate(0,0,1))&&g.PlacementOK&&g.Tier==Fast{found=true;break}}
   if found{continue}
   ok,e:=ProvisionWirelessDay(ctx,conn,spaces,fastSpace,stream,day);if e!=nil{return count,e};if ok{count++}
  }
 }
 return count,nil
}
