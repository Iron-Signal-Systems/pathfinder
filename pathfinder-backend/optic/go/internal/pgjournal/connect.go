package pgjournal

import (
 "context"
 "database/sql"
 "errors"
 "fmt"
 "net"
 "os"
 "path/filepath"
 "regexp"
 "strings"
 "time"

 "github.com/jackc/pgx/v5"
 "github.com/jackc/pgx/v5/stdlib"
)

const databaseName="pathfinder_optic"
const loginName="pathfinder_optic"
const schemaRevision=29
var socketPattern=regexp.MustCompile("^/[A-Za-z0-9_./-]{1,80}$")

// Connect accepts only the dedicated instance's local Unix socket. No DSN,
// TCP fallback, passwords, service files or ambient PG environment overrides.
func Connect(ctx context.Context,dir string,port,maxConnections int,timeout time.Duration)(*sql.DB,error){
 return connectRevision(ctx,dir,port,maxConnections,timeout,schemaRevision)
}

// The production entry point always pins the current revision. The internal
// helper also permits the historical migration fixture to test revision 27.
func connectRevision(ctx context.Context,dir string,port,maxConnections int,timeout time.Duration,wantRevision int)(*sql.DB,error){
 if !socketPattern.MatchString(dir)||filepath.Clean(dir)!=dir||port<1||port>65535||maxConnections<1||maxConnections>16||timeout<=0||timeout>time.Minute{return nil,errors.New("invalid OPTIC connection settings")}
 for _,v:=range os.Environ(){if strings.HasPrefix(v,"PG"){return nil,errors.New("ambient PostgreSQL environment is not permitted")}}
 st,e:=os.Lstat(dir);if e!=nil{return nil,e};if !st.IsDir(){return nil,errors.New("database socket directory is not a directory")}
 sock:=filepath.Join(dir,fmt.Sprintf(".s.PGSQL.%d",port))
 st,e=os.Lstat(sock);if e!=nil{return nil,e};if st.Mode()&os.ModeSocket==0{return nil,errors.New("dedicated PostgreSQL socket missing")}
 cfg,e:=pgx.ParseConfig(fmt.Sprintf("host=%s port=%d dbname=%s user=%s sslmode=disable passfile=/dev/null connect_timeout=%d",dir,port,databaseName,loginName,int((timeout+time.Second-1)/time.Second)))
 if e!=nil{return nil,errors.New("invalid dedicated database configuration")}
 if cfg.Host!=dir||cfg.Database!=databaseName||cfg.User!=loginName||cfg.Password!=""||len(cfg.Fallbacks)!=0||cfg.TLSConfig!=nil{return nil,errors.New("unexpected PostgreSQL connection configuration")}
 cfg.RuntimeParams=map[string]string{"application_name":"pathfinder-optic","search_path":"pg_catalog","statement_timeout":fmt.Sprint(timeout.Milliseconds()),"lock_timeout":fmt.Sprint(timeout.Milliseconds()),"idle_in_transaction_session_timeout":fmt.Sprint(timeout.Milliseconds())}
 dialer:=net.Dialer{Timeout:timeout}
 cfg.DialFunc=func(c context.Context,network,address string)(net.Conn,error){
  if network!="unix"||address!=sock{return nil,errors.New("non-OPTIC socket connection rejected")}
  return dialer.DialContext(c,network,address)
 }
 db:=stdlib.OpenDB(*cfg,stdlib.OptionAfterConnect(func(c context.Context,conn *pgx.Conn)error{
  var dbname,role,session string;var version,revision int;var safe bool
  e:=conn.QueryRow(c,"SELECT current_database(),current_user,session_user,current_setting('server_version_num')::integer, optic_runtime.runtime_revision(), NOT (rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls) AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_auth_members m WHERE m.member=r.oid) FROM pg_catalog.pg_roles r WHERE r.rolname=current_user").Scan(&dbname,&role,&session,&version,&revision,&safe)
  if e!=nil{return errors.New("OPTIC database identity or schema verification failed")}
  if dbname!=databaseName||role!=loginName||session!=loginName||version<180000||version>=190000||revision!=wantRevision||!safe{return errors.New("unexpected OPTIC database identity, privileges or revision")}
  return nil
 }))
 db.SetMaxOpenConns(maxConnections);db.SetMaxIdleConns(maxConnections);db.SetConnMaxIdleTime(5*time.Minute);db.SetConnMaxLifetime(30*time.Minute)
 check,cancel:=context.WithTimeout(ctx,timeout);defer cancel()
 if e=db.PingContext(check);e!=nil{db.Close();return nil,e}
 return db,nil
}
