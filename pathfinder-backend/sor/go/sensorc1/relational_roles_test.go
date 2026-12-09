package sensorc1
import(
 "context"
 "os"
 "testing"
 "github.com/jackc/pgx/v5"
)
func TestRetainedRolesPostgres(t *testing.T){
 dsn:=os.Getenv("PF_A_STAGE_DSN");if dsn==""{t.Skip("disposable fixture required")}
 ctx:=context.Background();conn,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer conn.Close(ctx)
 for _,x:=range []struct{role,table,priv string;want bool}{
 {"pf_retained_a","pathfinder_a_stage.sensor_observation","INSERT",true},
 {"pf_retained_a","pathfinder_a_stage.sensor_observation","DELETE",false},
 {"pf_retained_a","pathfinder_c_retained.batch_completion","INSERT",false},
 {"pf_retained_b","pathfinder_a_stage.sensor_observation","SELECT",true},
 {"pf_retained_b","pathfinder_a_stage.sensor_observation","INSERT",false},
 {"pf_retained_b","pathfinder_c_retained.batch_completion","SELECT",false},
 {"pf_retained_c","pathfinder_a_stage.sensor_observation","SELECT",true},
 {"pf_retained_c","pathfinder_a_stage.sensor_observation","DELETE",false},
 {"pf_retained_c","pathfinder_c_retained.observation_summary","UPDATE",true},
 {"pf_retained_c","pathfinder_c_retained.observation_summary","DELETE",false},
 {"pf_retained_c","pathfinder_c_retained.expired_day","INSERT",false},
 {"pf_retained_reclaim","pathfinder_a_stage.sensor_observation","DELETE",false},
 {"pf_retained_reclaim","pathfinder_c_retained.batch_completion","UPDATE",false},
 }{
  var got bool
  if e=conn.QueryRow(ctx,"SELECT has_table_privilege($1,$2,$3)",x.role,x.table,x.priv).Scan(&got);e!=nil||got!=x.want{t.Fatal(x,got,e)}
 }
 for _,role:=range []string{"pf_retained_a","pf_retained_b","pf_retained_c","pf_retained_reclaim"}{
  var terminal bool
  if e=conn.QueryRow(ctx,"SELECT has_function_privilege($1,'pathfinder_c_retained.commit_individual(uuid,text)','EXECUTE')",role).Scan(&terminal);e!=nil||terminal!=(role=="pf_retained_c"){t.Fatal(role,terminal,e)}
  var temp bool
  if e=conn.QueryRow(ctx,"SELECT has_database_privilege($1,current_database(),'TEMPORARY')",role).Scan(&temp);e!=nil||temp!=(role=="pf_retained_a"||role=="pf_retained_c"){t.Fatal(role,temp,e)}
  var execute bool
  if e=conn.QueryRow(ctx,"SELECT has_function_privilege($1,'pathfinder_a_stage.reclaim_committed(uuid,text,text,bigint,bigint,bigint,bigint,bigint,bigint)','EXECUTE')",role).Scan(&execute);e!=nil||execute!=(role=="pf_retained_reclaim"){t.Fatal(role,execute,e)}
 }
}
