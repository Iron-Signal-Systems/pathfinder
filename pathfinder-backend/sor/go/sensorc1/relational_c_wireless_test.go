package sensorc1
import(
 "context"
 "os"
 "testing"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
 "github.com/jackc/pgx/v5"
)
func TestRelationalCWirelessPostgres(t *testing.T){
 dsn:=os.Getenv("PF_A_STAGE_DSN");if dsn==""{t.Skip("disposable fixture required")}
 ctx:=context.Background();conn,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer conn.Close(ctx)
 for _,name:=range []string{"sensor_wifi_window","sensor_bt_classic_window","sensor_ble_window"}{if _,e=conn.Exec(ctx,"CREATE TABLE pathfinder_c_retained."+name+"_fixture PARTITION OF pathfinder_c_retained."+name+" DEFAULT");e!=nil{t.Fatal(e)}}
 a,e:=prepareRelationalAStage(ctx,conn);if e!=nil{t.Fatal(e)}
 bc,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer bc.Close(ctx)
 if _,e=bc.Exec(ctx,"SET ROLE pf_stage_test_b; SET default_transaction_read_only=on");e!=nil{t.Fatal(e)}
 v,e:=prepareRelationalBStage(ctx,bc);if e!=nil{t.Fatal(e)}
 c,e:=prepareRelationalCStage(ctx,conn);if e!=nil{t.Fatal(e)}
 sensor:=LiveSensor{SensorID:"wireless-original-fixture",SensorUUID:"00000000-0000-0000-0000-000000000011"}
 dir,root:=t.TempDir(),t.TempDir()
 if e=os.Chmod(root,0750);e!=nil{t.Fatal(e)}
 ssid:="";r:=w.WiFiRecord{SchemaVersion:1,SensorID:sensor.SensorID,CaptureInstance:"epoch",InterfaceName:"wlan0",CaptureMethod:"passive_frame",TimestampSource:"driver_clock",Kind:"beacon",DecodeState:"complete",WindowSeconds:300,Count:3000,FirstNS:1,LastNS:2,Facts:w.WiFiFacts{SSIDHex:&ssid,PairwiseCiphers:[]string{"000fac04","000fac04"}}}
 raw,e:=w.Encode(r);if e!=nil{t.Fatal(e)}
 payload:=append(append([]byte{},raw...),'\n')
 r.FirstNS=3;r.LastNS=4;r.Count=7
 raw,e=w.Encode(r);if e!=nil{t.Fatal(e)};payload=append(payload,raw...);payload=append(payload,'\n')
 r.Kind="association_request";r.Count=1;r.FirstNS=5;r.LastNS=5
 raw,e=w.Encode(r);if e!=nil{t.Fatal(e)};payload=append(payload,raw...);payload=append(payload,'\n')
 key,_:=wirelessOriginalFixture(t,dir,"c-wireless",payload,3,1,5)
 if _,e=commitRelationalAWireless[w.WiFiFacts](ctx,a,dir,key,sensor,1);e!=nil{t.Fatal(e)}
 if _,e=c.commit(ctx,dir,root,key,sensor);e==nil{t.Fatal("C accepted without B")}
 if e=verifyAndPublishStageWireless[w.WiFiFacts](ctx,v,dir,root,key,sensor,1);e!=nil{t.Fatal(e)}
 got,e:=c.commit(ctx,dir,root,key,sensor);if e!=nil||got.Summarized!=2||got.Individual!=1||got.Replay{t.Fatal(got,e)}
 again,e:=c.commit(ctx,dir,root,key,sensor);if e!=nil||!again.Replay{t.Fatal(again,e)}
 var facts,windows,count,reports int
 if e=conn.QueryRow(ctx,"SELECT (SELECT count(*) FROM pathfinder_c_retained.sensor_wifi_fact),(SELECT count(*) FROM pathfinder_c_retained.sensor_wifi_window),(SELECT sum(source_records) FROM pathfinder_c_retained.sensor_wifi_window),(SELECT sum(report_count) FROM pathfinder_c_retained.sensor_wifi_window)").Scan(&facts,&windows,&count,&reports);e!=nil||facts!=2||windows!=2||count!=3||reports!=3008{t.Fatal(facts,windows,count,reports,e)}
 meta,e:=sensoringest.ReadReadyReceipt(dir,key);if e!=nil{t.Fatal(e)}
 _,plan,e:=wirelessOriginalPlan[w.WiFiFacts](dir,key,sensor);if e!=nil{t.Fatal(e)}
 if e=conn.QueryRow(ctx,"SELECT represented_reports FROM pathfinder_c_retained.wireless_reports WHERE batch_id=$1::uuid",plan.BatchUUID).Scan(&reports);e!=nil||reports!=3008||meta.RecordCount!=3{t.Fatal(reports,e)}
}
