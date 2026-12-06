//go:build freebsd || linux

package runtime

import (
 "context"
 "errors"
 "fmt"

 "github.com/jackc/pgx/v5"
)

const CatalogRole="pathfinder_archive_correlation_reader"
const TargetRole="pathfinder_correlation_runtime"

// CheckDB is read-only and verifies the expected dedicated login and
// critical privilege boundary. Cross-database CONNECT and network
// isolation must additionally be enforced by provisioning.
func CheckDB(ctx context.Context,db *pgx.Conn,catalog bool)error{
 var user,session,database string
 var elevated,member,owner bool
 e:=db.QueryRow(ctx,`SELECT current_user,session_user,current_database(),
 (SELECT rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls FROM pg_roles WHERE rolname=current_user),
 EXISTS(SELECT 1 FROM pg_auth_members m JOIN pg_roles r ON r.oid=m.member WHERE r.rolname=current_user),
 EXISTS(SELECT 1 FROM pg_database d JOIN pg_roles r ON r.oid=d.datdba WHERE d.datname=current_database() AND r.rolname=current_user)`).Scan(&user,&session,&database,&elevated,&member,&owner)
 if e!=nil{return e}
 expected:=TargetRole;if catalog{expected=CatalogRole}
 if user!=expected||session!=expected||elevated||member||owner{return errors.New("unexpected or elevated database identity")}
 var ok bool
 if catalog{
  e=db.QueryRow(ctx,`SELECT has_table_privilege(current_user,'archive_catalog.correlation_feed_status','SELECT')
   AND has_table_privilege(current_user,'archive_catalog.correlation_discovery','SELECT')
   AND NOT has_table_privilege(current_user,'archive_catalog.archive_original','SELECT,INSERT,UPDATE,DELETE,TRUNCATE')
   AND NOT has_schema_privilege(current_user,'archive_catalog','CREATE')
   AND NOT has_database_privilege(current_user,current_database(),'CREATE')`).Scan(&ok)
 }else{
  e=db.QueryRow(ctx,`SELECT has_table_privilege(current_user,'correlation.discovery_status','SELECT')
   AND has_function_privilege(current_user,'correlation.stage_page(uuid,bigint,bigint,jsonb,jsonb)','EXECUTE')
   AND has_function_privilege(current_user,'correlation.finish_pending(bigint)','EXECUTE')
   AND has_database_privilege(current_user,current_database(),'TEMP')
   AND NOT has_database_privilege(current_user,current_database(),'CREATE')
   AND NOT has_schema_privilege(current_user,'correlation','CREATE')
   AND NOT has_table_privilege(current_user,'correlation.original_candidate','INSERT,UPDATE,DELETE,TRUNCATE')
   AND NOT has_table_privilege(current_user,'correlation.pending_original','DELETE,TRUNCATE')
   AND NOT has_table_privilege(current_user,'correlation.original_contribution','UPDATE,DELETE,TRUNCATE')`).Scan(&ok)
 }
 if e!=nil{return e}
 if !ok{return fmt.Errorf("database privilege boundary rejected for %s",expected)}
 return nil
}
