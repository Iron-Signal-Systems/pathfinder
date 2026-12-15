package publisher

import (
 "bytes"
 "context"
 "crypto/ed25519"
 "database/sql"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net"
 "os"
 "path/filepath"
 "regexp"
 "strings"
 "time"

 "github.com/jackc/pgx/v5"
 "github.com/jackc/pgx/v5/stdlib"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/projection"
)

const LoginName="pathfinder_optic_publisher"
var identifierPattern=regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$")
var dbPattern=regexp.MustCompile("^[a-z][a-z0-9_]{0,62}$")
var epochPattern=regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")
var pathPattern=regexp.MustCompile("^/[A-Za-z0-9_./-]{1,511}$")

type ServiceConfig struct{
 Version int `json:"version"`
 Authority string `json:"authority"`
 Scope string `json:"scope"`
 Epoch string `json:"epoch"`
 Database string `json:"database"`
 SocketDir string `json:"socket_dir"`
 SocketPort int `json:"socket_port"`
 SeedFile string `json:"seed_file"`
 AckPublicKey string `json:"ack_public_key"`
 RetiredDir string `json:"retired_dir"`
 PendingDir string `json:"pending_dir"`
 AckDir string `json:"ack_dir"`
 CompletedDir string `json:"completed_dir"`
 MaxRecords int `json:"max_records"`
 ScanLimit int `json:"scan_limit"`
 MaxSequence int64 `json:"max_sequence"`
 PollSeconds int `json:"poll_seconds"`
 TimeoutSeconds int `json:"timeout_seconds"`
}
func DecodeServiceConfig(r io.Reader)(ServiceConfig,error){
 var c ServiceConfig
 raw,e:=io.ReadAll(io.LimitReader(r,65537));if e!=nil||len(raw)>65536{return c,errors.New("invalid publisher configuration size")}
 // Flat strict object; reject duplicate keys, nulls and case aliases.
 d:=json.NewDecoder(bytes.NewReader(raw));t,e:=d.Token();if e!=nil||t!=json.Delim('{'){return c,errors.New("publisher configuration must be an object")}
 seen:=map[string]bool{}
 allowed:=strings.Fields("version authority scope epoch database socket_dir socket_port seed_file ack_public_key retired_dir pending_dir ack_dir completed_dir max_records scan_limit max_sequence poll_seconds timeout_seconds")
 for d.More(){t,e=d.Token();if e!=nil{return c,e};k,ok:=t.(string);if !ok||seen[k]{return c,errors.New("duplicate publisher configuration field")};valid:=false;for _,a:=range allowed{if k==a{valid=true;break}};if !valid{return c,errors.New("unknown publisher configuration field")};seen[k]=true;var v json.RawMessage;if e=d.Decode(&v);e!=nil{return c,e};if string(v)=="null"{return c,errors.New("null publisher configuration field")}}
 if _,e=d.Token();e!=nil{return c,e};if _,e=d.Token();e!=io.EOF{return c,errors.New("trailing publisher configuration")}
 if len(seen)!=len(allowed){return c,errors.New("missing publisher configuration field")}
 d=json.NewDecoder(bytes.NewReader(raw));d.DisallowUnknownFields();if e=d.Decode(&c);e!=nil{return c,e};return c,c.Validate()
}
func(c ServiceConfig)Validate()error{
 if c.Version!=1||!identifierPattern.MatchString(c.Authority)||!identifierPattern.MatchString(c.Scope)||!epochPattern.MatchString(c.Epoch)||!dbPattern.MatchString(c.Database)||c.Database=="pathfinder_optic"||c.SocketPort<1||c.SocketPort>65535||len(c.SocketDir)>80||c.MaxRecords<1||c.MaxRecords>projection.MaxRecords||c.ScanLimit<1||c.ScanLimit>4096||c.MaxSequence<1||c.PollSeconds<1||c.PollSeconds>300||c.TimeoutSeconds<1||c.TimeoutSeconds>300{return errors.New("invalid publisher configuration bounds")}
 paths:=[]string{c.SocketDir,c.SeedFile,c.RetiredDir,c.PendingDir,c.AckDir,c.CompletedDir}
 for i,p:=range paths{if !pathPattern.MatchString(p)||filepath.Clean(p)!=p||p=="/"{return errors.New("invalid publisher path")};for _,q:=range paths[:i]{if p==q||strings.HasPrefix(p,q+"/")||strings.HasPrefix(q,p+"/"){return errors.New("publisher paths must be disjoint")}}}
 if filepath.Base(c.RetiredDir)!="retired"{return errors.New("receiver retired directory required")}
 _,e:=decodeKey(c.AckPublicKey);return e
}
func decodeKey(s string)([]byte,error){
 b,e:=hex.DecodeString(s);if e!=nil||len(b)!=32||hex.EncodeToString(b)!=s||bytes.Equal(b,make([]byte,32)){return nil,errors.New("invalid publisher key material")};return b,nil
}
func(c ServiceConfig)Supervisor()(Supervisor,ed25519.PrivateKey,error){
 if e:=c.Validate();e!=nil{return Supervisor{},nil,e}
 for _,d:=range []string{c.RetiredDir,c.PendingDir,c.AckDir,c.CompletedDir}{if e:=safeDir(d);e!=nil{return Supervisor{},nil,e}}
 raw,e:=readSmall(c.SeedFile,0600,64);if e!=nil{return Supervisor{},nil,e}
 seed,e:=decodeKey(string(raw));if e!=nil{return Supervisor{},nil,e}
 ack,e:=decodeKey(c.AckPublicKey);if e!=nil{return Supervisor{},nil,e}
 key:=ed25519.NewKeyFromSeed(seed)
 sup:=Supervisor{Dir:c.PendingDir,Binding:projection.Binding{Authority:c.Authority,Scope:c.Scope,Epoch:c.Epoch,PublicKey:key.Public().(ed25519.PublicKey)},AckKey:ed25519.PublicKey(ack)}
 if _,e=sup.initial();e!=nil{return Supervisor{},nil,e};return sup,key,nil
}
// ConnectService accepts only a pinned local Unix socket and distinct
// unprivileged peer login. No passwords, DSN, TCP or ambient PG overrides.
func(c ServiceConfig)ConnectService(ctx context.Context)(*sql.DB,error){
 if e:=c.Validate();e!=nil{return nil,e}
 for _,v:=range os.Environ(){if strings.HasPrefix(v,"PG"){return nil,errors.New("ambient PostgreSQL settings rejected")}}
 if e:=safeDir(c.SocketDir);e!=nil{return nil,e}
 sock:=filepath.Join(c.SocketDir,fmt.Sprintf(".s.PGSQL.%d",c.SocketPort))
 st,e:=os.Lstat(sock);if e!=nil||st.Mode()&os.ModeSocket==0{return nil,errors.New("publisher database socket missing")}
 timeout:=time.Duration(c.TimeoutSeconds)*time.Second
 cfg,e:=pgx.ParseConfig(fmt.Sprintf("host=%s port=%d dbname=%s user=%s sslmode=disable passfile=/dev/null connect_timeout=%d",c.SocketDir,c.SocketPort,c.Database,LoginName,c.TimeoutSeconds))
 if e!=nil||cfg.Host!=c.SocketDir||cfg.Database!=c.Database||cfg.User!=LoginName||cfg.Password!=""||len(cfg.Fallbacks)!=0||cfg.TLSConfig!=nil{return nil,errors.New("invalid publisher database connection")}
 cfg.RuntimeParams=map[string]string{"application_name":"pathfinder-optic-publisher","search_path":"pg_catalog","default_transaction_read_only":"on","statement_timeout":fmt.Sprint(timeout.Milliseconds()),"lock_timeout":fmt.Sprint(timeout.Milliseconds()),"idle_in_transaction_session_timeout":fmt.Sprint(timeout.Milliseconds())}
 dialer:=net.Dialer{Timeout:timeout}
 cfg.DialFunc=func(ctx context.Context,network,address string)(net.Conn,error){if network!="unix"||address!=sock{return nil,errors.New("nonpublisher socket rejected")};return dialer.DialContext(ctx,network,address)}
 db:=stdlib.OpenDB(*cfg,stdlib.OptionAfterConnect(func(ctx context.Context,conn *pgx.Conn)error{
  var database,role,session string;var safe bool
  e:=conn.QueryRow(ctx,`SELECT current_database(),current_user,session_user,current_setting('default_transaction_read_only')='on'
 AND NOT (rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls)
 AND NOT EXISTS(SELECT 1 FROM pg_catalog.pg_auth_members m WHERE m.member=r.oid)
 AND NOT has_database_privilege(current_database(),'CREATE')
 AND NOT has_schema_privilege('pathfinder','CREATE')
 AND NOT EXISTS(SELECT 1 FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='pathfinder' AND c.relkind IN ('r','p','v','m','f') AND (c.relowner=r.oid OR has_table_privilege(c.oid,'INSERT,UPDATE,DELETE,TRUNCATE,TRIGGER') OR has_any_column_privilege(c.oid,'INSERT,UPDATE')))
 AND NOT EXISTS(SELECT 1 FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid=c.relnamespace JOIN pg_catalog.pg_attribute a ON a.attrelid=c.oid
 WHERE n.nspname='pathfinder' AND c.relkind IN ('r','p','v','m','f') AND a.attnum>0 AND NOT a.attisdropped
 AND has_column_privilege(c.oid,a.attnum,'SELECT') AND NOT ((c.relname='sensor' AND a.attname IN ('sensor_id','sensor_key'))
 OR (c.relname='sensor_batch' AND a.attname IN ('batch_id','sensor_id','payload_sha256','record_count','payload_bytes','preserved_at','stream','schema_version','wire_batch_id'))
 OR (c.relname='sensor_batch_index_completion' AND a.attname IN ('batch_id','indexed_record_count'))
 OR (c.relname='sensor_observation' AND a.attname IN ('observation_id','record_ordinal','observed_at_ns','interface_name','vlan_id','protocol','source_ip','destination_ip','source_port','destination_port','dns_query_name','tls_sni','batch_id','sensor_id'))))
 FROM pg_catalog.pg_roles r WHERE rolname=current_user`).Scan(&database,&role,&session,&safe)
  if e!=nil||database!=c.Database||role!=LoginName||session!=LoginName||!safe{return errors.New("publisher database role or permissions rejected")}
  // Parse and authorize precisely the required columns without reading data.
  for _,q:=range []string{
   "SELECT batch_id,sensor_id,payload_sha256,record_count,payload_bytes,preserved_at,stream,schema_version,wire_batch_id FROM pathfinder.sensor_batch LIMIT 0",
   "SELECT sensor_id,sensor_key FROM pathfinder.sensor LIMIT 0",
   "SELECT batch_id,indexed_record_count FROM pathfinder.sensor_batch_index_completion LIMIT 0",
   "SELECT observation_id,record_ordinal,observed_at_ns,interface_name,vlan_id,protocol,source_ip,destination_ip,source_port,destination_port,dns_query_name,tls_sni,batch_id,sensor_id FROM pathfinder.sensor_observation LIMIT 0",
  }{if _,e=conn.Exec(ctx,q);e!=nil{return errors.New("publisher source projection contract unavailable")}}
  return nil
 }))
 db.SetMaxOpenConns(1);db.SetMaxIdleConns(1);db.SetConnMaxLifetime(30*time.Minute)
 check,cancel:=context.WithTimeout(ctx,timeout);defer cancel()
 if e=db.PingContext(check);e!=nil{db.Close();return nil,e};return db,nil
}
