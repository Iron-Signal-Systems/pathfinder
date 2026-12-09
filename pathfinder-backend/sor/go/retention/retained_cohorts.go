package retention

import (
 "context"
 "errors"
 "fmt"
 "time"

 "github.com/jackc/pgx/v5"
)

// Retained C only. These names are an explicit schema contract, not user
// supplied table names. Every child follows its parent's UTC cohort.
const retainedSchema="pathfinder_c_retained"
const RetainedMaintenanceKey="pathfinder-retained-c-maintenance-v1"
type retainedParent struct{name,kind string}
var retainedFamilies=map[string][]retainedParent{
 "observations":{{"observation_summary","ns"},{"observation_event","time"},{"observation_dns_question","time"},{"observation_dns_record","time"},{"observation_enrichment_name","time"},
 {"sensor_observation_control","time"},
 {"sensor_observation_vlan_tag","time"},
 {"sensor_observation_fragment","time"},
 {"sensor_observation_stp","time"},
 {"sensor_observation_stp_mstp_instances","time"},
 {"sensor_observation_cdp","time"},
 {"sensor_observation_cdp_tlvs","time"},
 {"sensor_observation_cdp_tlvs_addresses","time"},
 {"sensor_observation_lldp","time"},
 {"sensor_observation_lldp_tlvs","time"},
 {"sensor_observation_dhcp_v4","time"},
 {"sensor_observation_dhcp_v4_options","time"},
 {"sensor_observation_nd","time"},
 {"sensor_observation_nd_options","time"},
 {"sensor_observation_eapol","time"},
 {"sensor_observation_radius","time"},
 {"sensor_observation_radius_attributes","time"},
 {"sensor_observation_llmnr","time"},
 {"sensor_observation_llmnr_questions","time"},
 {"sensor_observation_llmnr_records","time"},
 {"sensor_observation_llmnr_records_nb_addresses","time"},
 {"sensor_observation_nbns","time"},
 {"sensor_observation_nbns_questions","time"},
 {"sensor_observation_nbns_records","time"},
 {"sensor_observation_nbns_records_nb_addresses","time"},
 {"sensor_observation_eigrp","time"},
 {"sensor_observation_eigrp_tlvs","time"},
 {"sensor_observation_ospf","time"},
 {"sensor_observation_igmp","time"},
 {"sensor_observation_igmp_groups","time"},
 {"sensor_observation_lacp","time"},
 {"sensor_observation_lacp_tlvs","time"},
 {"sensor_observation_dhcp_v6","time"},
 {"sensor_observation_dhcp_v6_option","time"}},
 "conntrack":{{"sensor_conntrack_event","time"}},
 "identity":{{"sensor_identity_snapshot","time"},{"sensor_identity_endpoint","time"}},
 "health":{{"sensor_health","time"},{"sensor_health_interface","time"},{"sensor_health_storage","time"},{"sensor_health_lifecycle","time"}},
 "wifi":{{"sensor_wifi_window","date"}},
 "bluetooth_classic":{{"sensor_bt_classic_window","date"}},
 "bluetooth_le":{{"sensor_ble_window","date"}},
}
func retainedDayValid(day time.Time)bool{
 return !day.IsZero()&&day.Equal(day.UTC().Truncate(24*time.Hour))&&day.Year()>=1970&&day.Year()<=2261
}
func retainedSpaces(spaces map[string]Tier)(map[Tier]string,error){
 if len(spaces)!=3{return nil,errors.New("three distinct retained tablespaces required")}
 out:=map[Tier]string{}
 for name,t:=range spaces{if name==""||out[t]!=""||(t!=Fast&&t!=Warm&&t!=Cold){return nil,errors.New("invalid retained tablespace map")};out[t]=name}
 return out,nil
}
func retainedSettings(ctx context.Context,tx pgx.Tx)error{
 if e:=correlationProvisionSettings(ctx,tx);e!=nil{return e}
 var safe bool
 if e:=tx.QueryRow(ctx,"SELECT current_database()='pathfinder_c1_clone'").Scan(&safe);e!=nil{return e}
 if !safe{return errors.New("isolated retained maintenance required")}
 // C workers share this fence for their entire write transaction.
 // Start with one maintenance fence, benchmark contention before sharding.
 _,e:=tx.Exec(ctx,"SELECT pg_advisory_xact_lock(hashtextextended($1,0))",RetainedMaintenanceKey)
 return e
}
func retainedBound(ctx context.Context,tx pgx.Tx,p retainedParent,day time.Time)(string,error){
 var b string;end:=day.AddDate(0,0,1)
 switch p.kind{
 case "ns":e:=tx.QueryRow(ctx,"SELECT format('FOR VALUES FROM (%L) TO (%L)',$1::bigint,$2::bigint)",day.UnixNano(),end.UnixNano()).Scan(&b);return b,e
 case "time":e:=tx.QueryRow(ctx,"SELECT format('FOR VALUES FROM (%L) TO (%L)',$1::timestamptz,$2::timestamptz)",day,end).Scan(&b);return b,e
 case "date":e:=tx.QueryRow(ctx,"SELECT format('FOR VALUES FROM (%L) TO (%L)',$1::date,$2::date)",day.Format("2006-01-02"),end.Format("2006-01-02")).Scan(&b);return b,e
 }
 return "",errors.New("invalid retained partition key")
}
// Read actual attached leaf identity, exact bounds, heap, TOAST and index
// placement. No reliance on a separate mutable inventory table.
func retainedLeaf(ctx context.Context,tx pgx.Tx,p retainedParent,day time.Time)(name,space string,err error){
 name=p.name+"_"+day.Format("20060102")
 // PostgreSQL deparser quotes numeric literals as appropriate; normalize
 // by asking it to compare typed endpoints rather than textual formatting.
 var present bool
 if err=tx.QueryRow(ctx,"SELECT to_regclass($1) IS NOT NULL",pgx.Identifier{retainedSchema,name}.Sanitize()).Scan(&present);err!=nil{return}
 if !present{return name,"",nil}
 var lo,hi string;var safe bool
 err=tx.QueryRow(ctx,`WITH db AS (SELECT dattablespace FROM pg_database WHERE datname=current_database()),
 leaf AS(SELECT c.oid,c.reltoastrelid,c.relkind,c.relpersistence,c.relnamespace,i.inhdetachpending,
 regexp_match(pg_get_expr(c.relpartbound,c.oid),$re$^FOR VALUES FROM \(([^)]+)\) TO \(([^)]+)\)$re$) bounds,
 coalesce(nullif(c.reltablespace,0),db.dattablespace) sp
 FROM pg_class c JOIN pg_inherits i ON i.inhrelid=c.oid CROSS JOIN db
 WHERE c.oid=$1::regclass AND i.inhparent=$2::regclass)
 SELECT trim(both '''' from leaf.bounds[1]),trim(both '''' from leaf.bounds[2]),t.spcname::text,
 leaf.relkind='r' AND leaf.relpersistence='p' AND leaf.relnamespace='pathfinder_c_retained'::regnamespace AND NOT leaf.inhdetachpending
 AND NOT EXISTS(SELECT 1 FROM pg_index i JOIN pg_class x ON x.oid=i.indexrelid WHERE i.indrelid IN(leaf.oid,leaf.reltoastrelid) AND (NOT i.indisvalid OR NOT i.indisready OR coalesce(nullif(x.reltablespace,0),db.dattablespace)<>leaf.sp))
 AND NOT EXISTS(SELECT 1 FROM pg_class x WHERE x.oid=leaf.reltoastrelid AND coalesce(nullif(x.reltablespace,0),db.dattablespace)<>leaf.sp)
 FROM leaf JOIN pg_tablespace t ON t.oid=leaf.sp CROSS JOIN db`,
 pgx.Identifier{retainedSchema,name}.Sanitize(),pgx.Identifier{retainedSchema,p.name}.Sanitize()).Scan(&lo,&hi,&space,&safe)
 if err!=nil{return}
 var exact bool;end:=day.AddDate(0,0,1)
 switch p.kind{
 case "ns":err=tx.QueryRow(ctx,"SELECT $1::text::bigint=$3::bigint AND $2::text::bigint=$4::bigint",lo,hi,day.UnixNano(),end.UnixNano()).Scan(&exact)
 case "time":err=tx.QueryRow(ctx,"SELECT $1::text::timestamptz=$3::timestamptz AND $2::text::timestamptz=$4::timestamptz",lo,hi,day,end).Scan(&exact)
 case "date":err=tx.QueryRow(ctx,"SELECT $1::text::date=$3::text::date AND $2::text::date=$4::text::date",lo,hi,day.Format("2006-01-02"),end.Format("2006-01-02")).Scan(&exact)
 }
 if err==nil&&(!safe||!exact){err=errors.New("retained leaf contract or placement mismatch")}
 return
}
// ProvisionRetainedDay prepares one explicit family/day on FAST. This
// candidate has no automatic historical creation or expiration authority.
// Existing complete days in other configured tiers are idempotent.
func ProvisionRetainedDay(ctx context.Context,conn *pgx.Conn,spaces map[string]Tier,family string,day time.Time)(bool,error){
 return provisionRetainedDay(ctx,conn,spaces,family,day,nil,time.Time{})
}
// Historical demand selects the proper age tier inside the same
// maintenance transaction that checks the tombstone and creates leaves.
func provisionRetainedDay(ctx context.Context,conn *pgx.Conn,spaces map[string]Tier,family string,day time.Time,policy *Policy,fixtureNow time.Time)(bool,error){
 if ctx==nil||conn==nil||!retainedDayValid(day)||len(retainedFamilies[family])==0{return false,errors.New("invalid retained provision request")}
 if _,ok:=ctx.Deadline();!ok{return false,errors.New("bounded maintenance context required")}
 mapping,e:=retainedSpaces(spaces);if e!=nil{return false,e}
 day=day.UTC()
 tx,e:=conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.ReadCommitted});if e!=nil{return false,e};defer tx.Rollback(context.Background())
 if e=retainedSettings(ctx,tx);e!=nil{return false,e}
 var expired bool
 if e=tx.QueryRow(ctx,"SELECT EXISTS(SELECT 1 FROM pathfinder_c_retained.expired_day WHERE family=$1 AND cohort_day=$2::date)",family,day.Format("2006-01-02")).Scan(&expired);e!=nil{return false,e}
 if expired{return false,errRetainedDayExpired}
 parents:=retainedFamilies[family]
 missing:=0;placement:=""
 for _,p:=range parents{
  var safe bool
  if e=tx.QueryRow(ctx,`SELECT c.relkind='p' AND NOT EXISTS(SELECT 1 FROM pg_inherits i JOIN pg_class l ON l.oid=i.inhrelid WHERE i.inhparent=c.oid AND (i.inhdetachpending OR l.relkind<>'r' OR l.relnamespace<>c.relnamespace OR pg_get_expr(l.relpartbound,l.oid)='DEFAULT')) FROM pg_class c WHERE c.oid=$1::regclass`,pgx.Identifier{retainedSchema,p.name}.Sanitize()).Scan(&safe);e!=nil{return false,e}
  if !safe{return false,errors.New("unsupported retained topology")}
  _,s,e:=retainedLeaf(ctx,tx,p,day);if e!=nil{return false,e}
  if s==""{missing++;continue}
  if spaces[s]==""||placement!=""&&placement!=s{return false,errors.New("mixed retained cohort placement")};placement=s
 }
 if missing==0{return false,tx.Commit(ctx)}
 if missing!=len(parents){return false,errors.New("partial retained cohort")}
 var belowFloor bool
 if e=tx.QueryRow(ctx,"SELECT $1::date<first_day FROM pathfinder_c_retained.creation_floor WHERE singleton",day.Format("2006-01-02")).Scan(&belowFloor);e!=nil{return false,e}
 if belowFloor{return false,errRetainedDayExpired}
 target:=Fast
 if policy!=nil{
  var now time.Time
  if e=tx.QueryRow(ctx,"SELECT clock_timestamp()").Scan(&now);e!=nil{return false,e}
  if !fixtureNow.IsZero(){now=fixtureNow}
  cut,e:=policy.At(now);if e!=nil{return false,e}
  if end:=day.AddDate(0,0,1);!end.After(now){
   target,e=cut.ClosedCohortTier(day,end,true);if e!=nil{return false,e}
  }
  if target==Expired{return false,errRetainedDayExpired}
 }
 fast:=mapping[target]
 if _,e=tx.Exec(ctx,"SELECT set_config('default_tablespace',$1,true)",fast);e!=nil{return false,e}
 for _,p:=range parents{
  bounds,e:=retainedBound(ctx,tx,p,day);if e!=nil{return false,e}
  name:=pgx.Identifier{retainedSchema,p.name+"_"+day.Format("20060102")}.Sanitize()
  parent:=pgx.Identifier{retainedSchema,p.name}.Sanitize()
  if _,e=tx.Exec(ctx,"CREATE TABLE "+name+" PARTITION OF "+parent+" "+bounds+" TABLESPACE "+pgx.Identifier{fast}.Sanitize());e!=nil{return false,fmt.Errorf("retained provision %s: %w",p.name,e)}
 }
 for _,p:=range parents{_,s,e:=retainedLeaf(ctx,tx,p,day);if e!=nil{return false,e};if s!=fast{return false,errors.New("retained provision placement mismatch")}}
 if e=tx.Commit(ctx);e!=nil{return false,e};return true,nil
}
// MoveRetainedDay moves an entire eligible C cohort and all indexes.
// No expiration, no A data, no legacy retention or file export.
func MoveRetainedDay(ctx context.Context,conn *pgx.Conn,policy Policy,spaces map[string]Tier,family string,day time.Time,target Tier)(bool,error){
 return moveRetainedDayAt(ctx,conn,policy,spaces,family,day,target,time.Time{})
}
func moveRetainedDayAt(ctx context.Context,conn *pgx.Conn,policy Policy,spaces map[string]Tier,family string,day time.Time,target Tier,fixtureNow time.Time)(bool,error){
 if ctx==nil||conn==nil||!retainedDayValid(day)||len(retainedFamilies[family])==0||(target!=Warm&&target!=Cold){return false,errors.New("invalid retained move request")}
 if _,ok:=ctx.Deadline();!ok{return false,errors.New("bounded maintenance context required")}
 mapping,e:=retainedSpaces(spaces);if e!=nil{return false,e}
 day=day.UTC()
 tx,e:=conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.ReadCommitted});if e!=nil{return false,e};defer tx.Rollback(context.Background())
 if e=retainedSettings(ctx,tx);e!=nil{return false,e}
 var now time.Time
 if e=tx.QueryRow(ctx,"SELECT clock_timestamp()").Scan(&now);e!=nil{return false,e}
 if !fixtureNow.IsZero(){now=fixtureNow}
 cut,e:=policy.At(now);if e!=nil{return false,e}
 want,e:=cut.ClosedCohortTier(day,day.AddDate(0,0,1),true);if e!=nil||(want!=target&&!(want==Expired&&target==Cold)){return false,errors.New("retained move is not age-eligible")}
 parents:=retainedFamilies[family];placement:="";names:=make([]string,0,len(parents))
 for _,p:=range parents{
  name,s,e:=retainedLeaf(ctx,tx,p,day);if e!=nil{return false,e}
  if s==""||spaces[s]==""||placement!=""&&s!=placement{return false,errors.New("incomplete or mixed retained cohort")};placement=s;names=append(names,name)
 }
 if spaces[placement]==target{return false,tx.Commit(ctx)}
 if tierRank(spaces[placement])>=tierRank(target){return false,errors.New("backward retained movement prohibited")}
 for _,name:=range names{
  if _,e=tx.Exec(ctx,"LOCK TABLE ONLY "+pgx.Identifier{retainedSchema,name}.Sanitize()+" IN ACCESS EXCLUSIVE MODE");e!=nil{return false,e}
 }
 for _,name:=range names{if e=moveLeaf(ctx,tx,retainedSchema,name,mapping[target]);e!=nil{return false,e}}
 for _,p:=range parents{_,s,e:=retainedLeaf(ctx,tx,p,day);if e!=nil{return false,e};if s!=mapping[target]{return false,errors.New("retained move placement mismatch")}}
 if e=tx.Commit(ctx);e!=nil{return false,e};return true,nil
}
