package retention

import("context";"os";"testing";"time")

func TestRetainedMaintenancePeer(t *testing.T){
 socket:=os.Getenv("PF_RETAINED_PEER_SOCKET");if socket==""{t.Skip("isolated peer fixture required")}
 ctx,cancel:=context.WithTimeout(context.Background(),15*time.Second);defer cancel()
 o:=RetainedScheduleOptions{Policy:Policy{FastDays:7,WarmCutoffDays:14,ColdExpirationDays:90,ColdExpirationEnabled:true},Spaces:map[string]Tier{"pg_default":Fast,"pf_fixture_warm":Warm,"pf_fixture_cold":Cold},MaxProvisions:1,MaxMoves:1,MaxExpirations:1,PassTimeout:time.Minute,PollInterval:time.Second}
 conn,e:=OpenRetainedMaintenance(ctx,socket,RetainedMaintenanceAuthorization,o);if e!=nil{t.Fatal(e)};defer conn.Close(context.Background())
 var user string;var local bool
 if e=conn.QueryRow(ctx,"SELECT session_user,inet_server_addr() IS NULL").Scan(&user,&local);e!=nil||user!=RetainedMaintenanceRole||!local{t.Fatal(user,local,e)}
}
