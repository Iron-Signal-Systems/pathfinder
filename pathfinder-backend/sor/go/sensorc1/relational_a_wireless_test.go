package sensorc1
import(
 "context"
 "os"
 "testing"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
 "github.com/jackc/pgx/v5"
)
func TestRelationalAWirelessPostgres(t *testing.T){
 dsn:=os.Getenv("PF_A_STAGE_DSN");if dsn==""{t.Skip("disposable fixture required")}
 ctx:=context.Background();conn,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer conn.Close(ctx)
 // Fixture only: authorize wireless batch/segment metadata in disposable DB.
 for _,q:=range []string{"ALTER TABLE pathfinder.sensor_batch DROP CONSTRAINT sensor_batch_stream_check","ALTER TABLE pathfinder.sensor_batch DROP CONSTRAINT sensor_batch_wire_schema_v6_check","ALTER TABLE pathfinder.sensor_segment DROP CONSTRAINT sensor_segment_stream_check","ALTER TABLE pathfinder.sensor_batch DISABLE TRIGGER sensor_batch_retention_admission","INSERT INTO pathfinder.sensor(sensor_id,sensor_key,sensor_type,display_name) VALUES('00000000-0000-0000-0000-000000000011','wireless-original-fixture','fixture','A wireless')"}{if _,e=conn.Exec(ctx,q);e!=nil{t.Fatal(e)}}
 a,e:=prepareRelationalAStage(ctx,conn);if e!=nil{t.Fatal(e)}
 sensor:=LiveSensor{SensorID:"wireless-original-fixture",SensorUUID:"00000000-0000-0000-0000-000000000011"}
 ssid:="";r:=w.WiFiRecord{SchemaVersion:1,SensorID:sensor.SensorID,CaptureInstance:"epoch",InterfaceName:"wlan0",CaptureMethod:"passive_frame",TimestampSource:"driver_clock",Kind:"beacon",DecodeState:"complete",WindowSeconds:300,Count:3000,FirstNS:1,LastNS:2,Facts:w.WiFiFacts{SSIDHex:&ssid,PairwiseCiphers:[]string{"000fac04","000fac04"}}}
 raw,e:=w.Encode(r);if e!=nil{t.Fatal(e)};payload:=append(append([]byte(nil),raw...),'\n')
 dir:=t.TempDir();key,_:=wirelessOriginalFixture(t,dir,"a-wireless",payload,1,1,2)
 if replay,e:=commitRelationalAWireless[w.WiFiFacts](ctx,a,dir,key,sensor,1);e!=nil||replay{t.Fatal(replay,e)}
 if replay,e:=commitRelationalAWireless[w.WiFiFacts](ctx,a,dir,key,sensor,1);e!=nil||!replay{t.Fatal(replay,e)}
 var obs,children,facts int
 if e=conn.QueryRow(ctx,"SELECT (SELECT count(*) FROM pathfinder_a_stage.sensor_wifi_observation),(SELECT count(*) FROM pathfinder_a_stage.sensor_wifi_suite),(SELECT count(*) FROM pathfinder.sensor_wifi_fact)").Scan(&obs,&children,&facts);e!=nil||obs!=1||children!=2||facts!=0{t.Fatal(obs,children,facts,e)}
 bad:=append(append([]byte(nil),payload...),[]byte("{}\n")...);badKey,_:=wirelessOriginalFixture(t,dir,"a-wireless-bad",bad,2,1,2)
 if _,e=commitRelationalAWireless[w.WiFiFacts](ctx,a,dir,badKey,sensor,1);e==nil{t.Fatal("bad original accepted")}
 if e=conn.QueryRow(ctx,"SELECT count(*) FROM pathfinder_a_stage.sensor_wifi_observation").Scan(&obs);e!=nil||obs!=1{t.Fatal("partial rows",obs,e)}
 // The wired fixture creates the independent B role in a separate CI run.
 // Create it here if this test is invoked by itself.
 if _,e=conn.Exec(ctx,"DO $$ BEGIN IF NOT EXISTS(SELECT 1 FROM pg_roles WHERE rolname='pf_stage_test_b') THEN CREATE ROLE pf_stage_test_b NOLOGIN; END IF; END $$; GRANT USAGE ON SCHEMA pathfinder,pathfinder_a_stage TO pf_stage_test_b; GRANT SELECT ON ALL TABLES IN SCHEMA pathfinder_a_stage TO pf_stage_test_b; GRANT SELECT ON pathfinder.sensor_batch,pathfinder.sensor_segment TO pf_stage_test_b");e!=nil{t.Fatal(e)}
 bc,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer bc.Close(ctx)
 if _,e=bc.Exec(ctx,"SET ROLE pf_stage_test_b; SET default_transaction_read_only=on");e!=nil{t.Fatal(e)}
 v,e:=prepareRelationalBStage(ctx,bc);if e!=nil{t.Fatal(e)}
 if _,e=verifyRelationalBWireless[w.WiFiFacts](ctx,v,dir,key,sensor,1);e!=nil{t.Fatal(e)}
 if _,e=conn.Exec(ctx,"UPDATE pathfinder_a_stage.sensor_wifi_suite SET selector=decode('000fac08','hex') WHERE ordinal=1");e!=nil{t.Fatal(e)}
 if _,e=verifyRelationalBWireless[w.WiFiFacts](ctx,v,dir,key,sensor,1);e==nil{t.Fatal("B accepted changed selector")}
}
