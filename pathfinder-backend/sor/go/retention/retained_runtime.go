package retention

import(
 "context"
 "encoding/json"
 "bytes"
 "errors"
 "io"
 "path/filepath"
 "regexp"
 "time"
 "github.com/jackc/pgx/v5"
)
const RetainedMaintenanceRole="pf_retained_maintenance"
const RetainedMaintenanceAuthorization="I_VERIFIED_AN_ISOLATED_PATHFINDER_RETAINED_CLONE"
type retainedRuntimeConfig struct{
 Retention json.RawMessage `json:"retention"`
 Socket string `json:"socket"`
 Role string `json:"role"`
 Fast string `json:"fast_tablespace"`
 Warm string `json:"warm_tablespace"`
 Cold string `json:"cold_tablespace"`
 Ahead *int `json:"ahead_days"`
 Provision *int `json:"max_provisions_per_pass"`
 Moves *int `json:"max_moves_per_pass"`
 Expirations *int `json:"max_expirations_per_pass"`
 Keys *int `json:"dictionary_keys_per_pass"`
 DemandCandidates *int `json:"demand_candidates_per_pass"`
 DemandProvisions *int `json:"demand_provisions_per_pass"`
 Poll string `json:"poll"`
 Timeout string `json:"pass_timeout"`
}
var retainedSocket=regexp.MustCompile(`^/[A-Za-z0-9_./-]+$`)
func ParseRetainedRuntime(raw []byte)(string,RetainedScheduleOptions,error){
 var zero RetainedScheduleOptions;var c retainedRuntimeConfig
 if len(raw)==0||len(raw)>16384{return "",zero,errors.New("invalid retained configuration size")}
 // Reject duplicate top-level keys before decoding the typed config.
 probe:=json.NewDecoder(bytes.NewReader(raw))
 tok,e:=probe.Token();if e!=nil||tok!=json.Delim('{'){return "",zero,errors.New("retained config object required")}
 seen:=map[string]bool{}
 for probe.More(){tok,e=probe.Token();if e!=nil{return "",zero,e};key,ok:=tok.(string);if !ok||seen[key]{return "",zero,errors.New("duplicate retained config key")};seen[key]=true;var value json.RawMessage;if e=probe.Decode(&value);e!=nil{return "",zero,e}}
 dec:=json.NewDecoder(bytes.NewReader(raw));dec.DisallowUnknownFields()
 if e=dec.Decode(&c);e!=nil{return "",zero,e}
 if e=dec.Decode(new(any));e!=io.EOF{return "",zero,errors.New("trailing retained config")}
 if c.Role!=RetainedMaintenanceRole||!retainedSocket.MatchString(c.Socket)||filepath.Clean(c.Socket)!=c.Socket||c.Ahead==nil||c.Provision==nil||c.Moves==nil||c.Expirations==nil||c.Keys==nil||c.DemandCandidates==nil||c.DemandProvisions==nil{return "",zero,errors.New("explicit retained maintenance configuration required")}
 p,e:=Parse(c.Retention);if e!=nil{return "",zero,e}
 poll,e:=time.ParseDuration(c.Poll);if e!=nil{return "",zero,e};timeout,e:=time.ParseDuration(c.Timeout);if e!=nil{return "",zero,e}
 o:=RetainedScheduleOptions{Policy:p,Spaces:map[string]Tier{c.Fast:Fast,c.Warm:Warm,c.Cold:Cold},AheadDays:*c.Ahead,MaxProvisions:*c.Provision,MaxMoves:*c.Moves,MaxExpirations:*c.Expirations,DictionaryKeys:*c.Keys,DemandCandidates:*c.DemandCandidates,DemandProvisions:*c.DemandProvisions,PollInterval:poll,PassTimeout:timeout}
 if e=o.validate();e!=nil{return "",zero,e};return c.Socket,o,nil
}
func checkRetainedMaintenanceRole(ctx context.Context,conn *pgx.Conn,requireSocket bool)error{
 var safe bool
 if e:=conn.QueryRow(ctx,`SELECT current_database()='pathfinder_c1_clone' AND current_user='pf_retained_maintenance'
 AND (NOT $1 OR inet_server_addr() IS NULL)
 AND current_setting('synchronous_commit')='on'
 AND NOT (SELECT rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls FROM pg_roles WHERE rolname=current_user)
 AND NOT EXISTS(SELECT 1 FROM pg_database WHERE datname='pathfinder' AND has_database_privilege(current_user,oid,'CONNECT'))
 AND (SELECT nspowner=(SELECT oid FROM pg_roles WHERE rolname=current_user) FROM pg_namespace WHERE nspname='pathfinder_c_retained')
 AND NOT EXISTS(SELECT 1 FROM pg_namespace WHERE nspname IN('pathfinder','pathfinder_a_stage','pathfinder_correlation') AND has_schema_privilege(current_user,oid,'CREATE'))
 AND NOT EXISTS(SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname IN('pathfinder','pathfinder_a_stage','pathfinder_correlation') AND c.relkind IN('r','p','v','m','f') AND (has_table_privilege(current_user,c.oid,'INSERT,UPDATE,DELETE,TRUNCATE,TRIGGER') OR has_any_column_privilege(current_user,c.oid,'INSERT,UPDATE')))
 AND NOT EXISTS(SELECT 1 FROM pg_roles r WHERE r.rolname IN('pf_retained_a','pf_retained_b','pf_retained_c','pf_retained_reclaim','pf_retained_reclaim_executor') AND pg_has_role(current_user,r.oid,'MEMBER'))`,requireSocket).Scan(&safe);e!=nil{return e}
 if !safe{return errors.New("unsafe retained maintenance authority")}
 return nil
}
func OpenRetainedMaintenance(ctx context.Context,socket,authorization string,o RetainedScheduleOptions)(*pgx.Conn,error){
 if ctx==nil||authorization!=RetainedMaintenanceAuthorization||!retainedSocket.MatchString(socket)||filepath.Clean(socket)!=socket{return nil,errors.New("explicit isolated local retained maintenance required")}
 if e:=o.validate();e!=nil{return nil,e}
 cfg,e:=pgx.ParseConfig("host="+socket+" port=5432 user="+RetainedMaintenanceRole+" dbname=pathfinder_c1_clone sslmode=disable connect_timeout=6");if e!=nil{return nil,e}
 cfg.Host=socket;cfg.Port=5432;cfg.User=RetainedMaintenanceRole;cfg.Database="pathfinder_c1_clone";cfg.Password="";cfg.TLSConfig=nil;cfg.Fallbacks=nil
 cfg.RuntimeParams=map[string]string{"application_name":"pathfinder-retained-maintenance","synchronous_commit":"on","default_transaction_read_only":"off"}
 conn,e:=pgx.ConnectConfig(ctx,cfg);if e!=nil{return nil,e}
 fail:=func(e error)(*pgx.Conn,error){conn.Close(context.Background());return nil,e}
 if e=checkRetainedMaintenanceRole(ctx,conn,true);e!=nil{return fail(e)}
 for name:=range o.Spaces{
  var ok bool
  if e=conn.QueryRow(ctx,"SELECT EXISTS(SELECT 1 FROM pg_tablespace WHERE spcname=$1 AND has_tablespace_privilege(current_user,oid,'CREATE'))",name).Scan(&ok);e!=nil{return fail(e)}
  if !ok{return fail(errors.New("configured retained tablespace CREATE privilege missing"))}
 }
 return conn,nil
}
