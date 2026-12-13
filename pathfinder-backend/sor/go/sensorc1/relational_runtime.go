package sensorc1

import(
 "context"
 "errors"
 "path/filepath"
 "time"

 "github.com/jackc/pgx/v5"
)

var retainedRuntimeRoles=map[relationalStageRole]string{
 relationalRoleA:"pf_retained_a",relationalRoleB:"pf_retained_b",relationalRoleC:"pf_retained_c",relationalRoleReclaim:"pf_retained_reclaim",
}
type RetainedStageOptions struct{
 Live LiveOptions
 BRoot,CRoot,Contract string
 MaxRecords,MaxBytes,WirelessRecords int
 ReclaimLimit int
 ReclaimTimeout time.Duration
 SlotMode bool
 ReportReclaim func(examined,deferred,completed,records,replayed int64)
}
func retainedRuntimeConnection(ctx context.Context,o LiveOptions)(*pgx.Conn,error){
 if ctx==nil||o.Authorization!=CloneWriteAuthorization||!localSocketPath.MatchString(o.Socket)||filepath.Clean(o.Socket)!=o.Socket||retainedRuntimeRoles[relationalStageRole(o.Side)]!=o.Role||o.Role==""{return nil,errors.New("retained runtime requires dedicated clone role and local Unix socket")}
 cfg,e:=pgx.ParseConfig("host="+o.Socket+" port=5432 user="+o.Role+" dbname="+CloneDatabase+" sslmode=disable connect_timeout=6");if e!=nil{return nil,e}
 cfg.Host=o.Socket;cfg.Port=5432;cfg.User=o.Role;cfg.Database=CloneDatabase;cfg.Password="";cfg.TLSConfig=nil;cfg.Fallbacks=nil
 cfg.RuntimeParams=map[string]string{"application_name":"pathfinder-retained-"+o.Side,"synchronous_commit":"on","standard_conforming_strings":"on","search_path":"pg_catalog,pg_temp"}
 for k,v:=range retainedStageSQLTuning(o.Side){cfg.RuntimeParams[k]=v}
 if o.Side=="b"{cfg.RuntimeParams["default_transaction_read_only"]="on"}else{cfg.RuntimeParams["default_transaction_read_only"]="off"}
 conn,e:=pgx.ConnectConfig(ctx,cfg);if e!=nil{return nil,e}
 if e=checkRetainedRuntimeRole(ctx,conn,o);e!=nil{conn.Close(context.Background());return nil,e}
 return conn,nil
}
// Session-local query planning, not a database-wide memory or durability
// change. B consumes every row of each cursor. C uses slot/batch-specific
// cardinalities rather than reusing a generic plan across recycled slots.
// work_mem is per plan node, not per session: keep the per-stage worker
// ceilings and measure temporary I/O and memory during acceptance.
func retainedStageSQLTuning(side string)map[string]string{
 switch side{
 case "b":return map[string]string{"cursor_tuple_fraction":"1.0","work_mem":"32MB"}
 case "c":return map[string]string{"plan_cache_mode":"force_custom_plan","work_mem":"64MB"}
 default:return nil
 }
}
func checkRetainedRuntimeRole(ctx context.Context,conn *pgx.Conn,o LiveOptions)error{
 var safe bool
 if e:=conn.QueryRow(ctx,`SELECT current_database()='pathfinder_c1_clone' AND current_user=$1
 AND inet_server_addr() IS NULL AND current_setting('synchronous_commit')='on'
 AND NOT (SELECT rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls FROM pg_roles WHERE rolname=current_user)
 AND NOT EXISTS(SELECT 1 FROM pg_database WHERE datname='pathfinder' AND has_database_privilege(current_user,oid,'CONNECT'))
 AND NOT EXISTS(SELECT 1 FROM pg_namespace WHERE nspname IN ('pathfinder','pathfinder_a_stage','pathfinder_c_retained') AND has_schema_privilege(current_user,oid,'CREATE'))
 AND NOT EXISTS(SELECT 1 FROM pg_roles r WHERE r.rolname IN ('pf_retained_a','pf_retained_b','pf_retained_c','pf_retained_reclaim','pf_retained_reclaim_executor') AND r.rolname<>current_user AND pg_has_role(current_user,r.oid,'MEMBER'))
 AND (current_setting('default_transaction_read_only')='on')=$2`,o.Role,o.Side=="b").Scan(&safe);e!=nil{return e}
 if !safe{return errors.New("unsafe retained runtime role/session")}
 return nil
}
// RunRetainedStage exposes only the isolated candidate, not the existing
// live pipeline. All role-specific connections are opened locally.
func RunRetainedStage(ctx context.Context,o RetainedStageOptions)error{
 if !o.SlotMode{return errors.New("retained runtime requires native slots; legacy processing is not supported")}
 live:=o.Live
 opts:=relationalDispatchOptions{ReadyRoot:live.Directory,BRoot:o.BRoot,CRoot:o.CRoot,Contract:o.Contract,MaxRecords:o.MaxRecords,MaxBytes:o.MaxBytes,WirelessRecords:o.WirelessRecords}
 if live.Side=="reclaim"{
  if e:=liveDirectory(live.StateDir,0700);e!=nil{return e}
  unlock,e:=lockLiveState(live.StateDir);if e!=nil{return e};defer unlock()
  // Establish the exact database identity before creating any workers.
  initial,e:=retainedRuntimeConnection(ctx,live);if e!=nil{return e}
  if e=checkNativeSlotEpoch(ctx,initial);e!=nil{closeReclaimConnection(&relationalAReclaimer{conn:initial});return e}
  oid,e:=liveRegister(ctx,live,initial.QueryRow)
  closeReclaimConnection(&relationalAReclaimer{conn:initial})
  if e!=nil{return e}
  open:=func(c context.Context)(*relationalAReclaimer,error){
   conn,e:=retainedRuntimeConnection(c,live);if e!=nil{return nil,e}
   fail:=func(e error)(*relationalAReclaimer,error){closeReclaimConnection(&relationalAReclaimer{conn:conn});return nil,e}
   if e=checkSlotRuntimeMode(c,conn,o.SlotMode);e!=nil{return fail(e)}
   actual,e:=liveRegister(c,live,conn.QueryRow);if e!=nil{return fail(e)}
   var contract string
   if e=conn.QueryRow(c,"SELECT pathfinder_c_retained.retained_contract()").Scan(&contract);e!=nil{return fail(e)}
   if actual!=oid||contract!=o.Contract{return fail(errors.New("reclamation database or contract changed"))}
   worker,e:=prepareRelationalAReclaimer(c,conn);if e!=nil{return fail(e)}
   return worker,nil
  }
  return runNativeSlotReclaim(ctx,live,opts,o.ReclaimLimit,o.ReclaimTimeout,open,func(p slotLabReclaimProgress){
   if o.ReportReclaim!=nil{o.ReportReclaim(p.Examined,p.Deferred,p.Slots,p.Records,0)}
  })
 }
 return runRelationalLive(ctx,live,opts,func(c context.Context)(*relationalDispatch,error){
  conn,e:=retainedRuntimeConnection(c,live);if e!=nil{return nil,e}
  if e=checkNativeSlotEpoch(c,conn);e!=nil{conn.Close(context.Background());return nil,e}
  d:=&relationalDispatch{role:relationalStageRole(live.Side),opts:opts,slotRouting:true,nativeOnly:true}
  switch d.role{
  case relationalRoleA:d.a,e=prepareRelationalAStage(c,conn)
  case relationalRoleB:d.b,e=prepareRelationalBStage(c,conn)
  case relationalRoleC:d.c,e=prepareRelationalCStage(c,conn)
  default:e=errors.New("unknown retained runtime role")
  }
  if e!=nil{conn.Close(context.Background());return nil,e}
  if d.a!=nil&&o.SlotMode{d.a.slotLabTarget=1000000}
  return d,nil
 })
}
