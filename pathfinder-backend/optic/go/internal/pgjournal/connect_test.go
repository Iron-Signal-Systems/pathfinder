package pgjournal

import(
 "context"
 "os"
 "testing"
 "time"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/source"
)
func TestDedicatedSocketIntegration(t *testing.T){
 dir:=os.Getenv("OPTIC_TEST_SOCKET_DIR");if dir==""{t.Skip("requires disposable PG18 Unix socket")}
 ctx,cancel:=context.WithTimeout(context.Background(),20*time.Second);defer cancel()
 db,e:=connectRevision(ctx,dir,5432,2,5*time.Second,27);if e!=nil{t.Fatal(e)};defer db.Close()
 if db.Stats().MaxOpenConnections!=2{t.Fatal("connection bound")}
 var n int
 if e=db.QueryRowContext(ctx,"SELECT optic_runtime.runtime_revision()").Scan(&n);e!=nil||n!=27{t.Fatal(n,e)}
 if e=db.QueryRowContext(ctx,"SELECT count(*) FROM optic_source.artifact").Scan(&n);e==nil{t.Fatal("runtime can directly read source table")}
 if _,e=db.ExecContext(ctx,"CREATE TABLE optic_runtime.forbidden_test(id integer)");e==nil{t.Fatal("runtime can create tables")}
 var ownerAuthority bool
 if e=db.QueryRowContext(ctx,"SELECT has_function_privilege(current_user,'optic_runtime.register_provider_binding(bytea,bigint,text,text,integer,integer)','EXECUTE')").Scan(&ownerAuthority);e!=nil||ownerAuthority{t.Fatal("runtime can register provider approval",ownerAuthority,e)}
 if e=db.QueryRowContext(ctx,"SELECT count(*) FROM optic_runtime.provider_status").Scan(&n);e==nil{t.Fatal("runtime has unrestricted provider status access")}
 if e=db.QueryRowContext(ctx,"SELECT count(*) FROM optic_lifecycle.snapshot_member").Scan(&n);e==nil{t.Fatal("runtime can directly read snapshot membership")}
 if e=db.QueryRowContext(ctx,"SELECT has_function_privilege(current_user,'optic_runtime.reconcile_next_snapshot(text[],integer)','EXECUTE')").Scan(&ownerAuthority);e!=nil||!ownerAuthority{t.Fatal("missing narrow lifecycle capability",ownerAuthority,e)}
 if result,did,e:=(LifecycleJournal{DB:db}).Step(ctx,[]string{"absent-profile"},100);e!=nil||did{t.Fatal(result,did,e)}
 j:=Journal{DB:db}
 if e=j.Approve(ctx,source.Collection{Provider:"fixture",Key:"absent",Adapter:"fixture",Enabled:true,CommercialUse:source.Allowed,PolicyRef:"fixture"});e==nil{t.Fatal("unapproved collection accepted")}
 var id [16]byte;id[0]=99
 state,e:=j.Lookup(ctx,id);if e!=nil||state.Outcome!="ABSENT"{t.Fatal(state,e)}
}
func TestRejectConnectionOverrides(t *testing.T){
 for _,dir:=range []string{"localhost","/tmp/../run","/tmp/a b","/"}{if db,e:=Connect(context.Background(),dir,5432,2,time.Second);e==nil{db.Close();t.Fatal("invalid socket accepted")}}
 t.Setenv("PGHOST","127.0.0.1")
 if db,e:=Connect(context.Background(),"/var/run/postgresql",5432,2,time.Second);e==nil{db.Close();t.Fatal("ambient override accepted")}
}

func TestThreatOnlySocketIntegration(t *testing.T){
 dir:=os.Getenv("OPTIC_TEST_THREAT_SOCKET_DIR");if dir==""{t.Skip("threat-only socket not configured")}
 ctx,cancel:=context.WithTimeout(context.Background(),15*time.Second);defer cancel()
 db,e:=Connect(ctx,dir,5432,2,5*time.Second);if e!=nil{t.Fatal(e)};defer db.Close()
 var revision int
 if e=db.QueryRowContext(ctx,"SELECT optic_runtime.runtime_revision()").Scan(&revision);e!=nil||revision!=28{t.Fatal(revision,e)}
 var allowed bool
 if e=db.QueryRowContext(ctx,"SELECT has_function_privilege(current_user,'optic_runtime.reclaim_observable_dictionary(integer)','EXECUTE') AND NOT has_function_privilege(current_user,'optic_runtime.accept_verified_projection(bytea,bytea,bytea)','EXECUTE')").Scan(&allowed);e!=nil||!allowed{t.Fatal(allowed,e)}
}
