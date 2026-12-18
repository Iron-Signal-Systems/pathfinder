package sensorc1
import(
 "context"
 "bytes"
 "crypto/sha256"
 "encoding/hex"
 "strings"
 "time"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/retention"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
 "os"
 "testing"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
 "github.com/jackc/pgx/v5"
)
func TestRelationalCWirelessPostgres(t *testing.T){
 dsn:=os.Getenv("PF_A_STAGE_DSN");if dsn==""{t.Skip("disposable fixture required")}
 ctx:=context.Background();conn,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer conn.Close(ctx)
 provisionWirelessTerminalFixture(t,ctx,conn,"wifi",time.Unix(0,0).UTC())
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
 if _,e=commitRelationalAWirelessDirectFixture[w.WiFiFacts](ctx,a,dir,key,sensor,1);e!=nil{t.Fatal(e)}
 if _,e=c.commit(ctx,dir,root,key,sensor);e==nil{t.Fatal("C accepted without B")}
 if e=verifyAndPublishStageWireless[w.WiFiFacts](ctx,v,dir,root,key,sensor,1);e!=nil{t.Fatal(e)}
 got,e:=c.commit(ctx,dir,root,key,sensor);if e!=nil||got.Summarized!=2||got.Individual!=1||got.Replay{t.Fatal(got,e)}
 again,e:=c.commit(ctx,dir,root,key,sensor);if e!=nil||!again.Replay{t.Fatal(again,e)}
 var facts,windows,count,reports int
 if e=conn.QueryRow(ctx,"SELECT (SELECT count(*) FROM pathfinder_c_retained.sensor_wifi_fact),(SELECT count(*) FROM pathfinder_c_retained.sensor_wifi_window),(SELECT sum(source_records) FROM pathfinder_c_retained.sensor_wifi_window),(SELECT sum(report_count) FROM pathfinder_c_retained.sensor_wifi_window)").Scan(&facts,&windows,&count,&reports);e!=nil||facts!=2||windows!=2||count!=3||reports!=3008{t.Fatal(facts,windows,count,reports,e)}
 meta,e:=sensoringest.ReadReadyReceipt(dir,key);if e!=nil{t.Fatal(e)}
 _,plan,e:=wirelessOriginalPlan[w.WiFiFacts](dir,key,sensor);if e!=nil{t.Fatal(e)}
 if e=conn.QueryRow(ctx,"SELECT represented_reports FROM pathfinder_c_retained.wireless_reports WHERE batch_id=$1::uuid",plan.BatchUUID).Scan(&reports);e!=nil||reports!=3008||meta.RecordCount!=3{t.Fatal(reports,e)}
 // Exercise each current wireless family through real retained receiver
 // admission, typed A and independent B, then the same C merge.
 eligible:=time.Date(2026,12,8,12,0,0,0,time.UTC)
 expired:=time.Date(2026,9,1,12,0,0,0,time.UTC)
 r.Kind="cache_read";r.CaptureMethod="cached_report";r.TimestampSource="api_report"
 bssid:="02:11:22:33:44:55";r.Facts.BSSID=&bssid
 runWirelessTerminalFixture(t,ctx,conn,a,v,sensor,"wifi",r,eligible,expired)
 address:="001122334455"
 classic:=w.ClassicRecord{SchemaVersion:1,SensorID:sensor.SensorID,CaptureInstance:"epoch",InterfaceName:"hci0",CaptureMethod:"active_discovery",TimestampSource:"api_report",Kind:"inquiry_result",DecodeState:"complete",WindowSeconds:300,Facts:w.ClassicFacts{Address:&w.Address{Kind:"classic_bdaddr",ValueHex:&address}}}
 runWirelessTerminalFixture(t,ctx,conn,a,v,sensor,"bluetooth_classic",classic,eligible,expired)
 le:=w.LERecord{SchemaVersion:1,SensorID:sensor.SensorID,CaptureInstance:"epoch",InterfaceName:"hci0",CaptureMethod:"passive_report",TimestampSource:"api_report",Kind:"advertisement",DecodeState:"complete",WindowSeconds:300,Facts:w.LEFacts{Address:&w.Address{Kind:"public",ValueHex:&address},Services:[]w.ServiceUUID{{Width:16,BytesHex:"180f"},{Width:16,BytesHex:"180f"}}}}
 runWirelessTerminalFixture(t,ctx,conn,a,v,sensor,"bluetooth_le",le,eligible,expired)

}

func provisionWirelessTerminalFixture(t *testing.T,ctx context.Context,conn *pgx.Conn,family string,day time.Time){
 t.Helper();bounded,cancel:=context.WithTimeout(ctx,90*time.Second);defer cancel()
 spaces:=map[string]retention.Tier{"pg_default":retention.Fast,"pf_fixture_warm":retention.Warm,"pf_fixture_cold":retention.Cold}
 if _,e:=retention.ProvisionRetainedDay(bounded,conn,spaces,family,day.UTC().Truncate(24*time.Hour));e!=nil{t.Fatal(e)}
}
func runWirelessTerminalFixture[T w.Facts](t *testing.T,ctx context.Context,conn *pgx.Conn,a *relationalAStage,v *relationalBStage,sensor LiveSensor,family string,r w.Record[T],eligible,expired time.Time){
 t.Helper()
 ready,root,croot:=t.TempDir(),t.TempDir(),t.TempDir()
 for _,p:=range []string{ready,root,croot}{if e:=os.Chmod(p,0750);e!=nil{t.Fatal(e)}}
 store,e:=sensoringest.OpenReadyCustodyV7Wireless(ready);if e!=nil{t.Fatal(e)}
 var contract string
 if e=conn.QueryRow(ctx,"SELECT pathfinder_c_retained.retained_contract()").Scan(&contract);e!=nil{t.Fatal(e)}
 if e=store.EnableCorrelationRetirementCandidate(sensoringest.CorrelationRetirementConfig{BRoot:root,CRoot:croot,ContractSHA256:contract});e!=nil{t.Fatal(e)}
 var payload []byte
 for j,at:=range []time.Time{expired,eligible,eligible}{
  r.WindowStartNS=at.UnixNano();r.FirstNS=r.WindowStartNS+int64(j+1);r.LastNS=r.FirstNS+1
  r.Count=[]int64{100,17,23}[j]
  raw,x:=w.Encode(r);if x!=nil{t.Fatal(x)};payload=append(payload,raw...);payload=append(payload,'\n')
 }
 digest:=sha256.Sum256(payload);h:=hex.EncodeToString(digest[:])
 d:=bulk.Descriptor{SensorID:sensor.SensorID,Stream:family,SchemaVersion:"1",BatchID:"terminal-"+family,PayloadSHA256:h,PayloadBytes:len(payload),RecordCount:3,Encoding:"identity",EncodedSHA256:h,EncodedBytes:len(payload)}
 p,e:=bulk.BuildPlan(bulk.Manifest{Members:[]bulk.Descriptor{d}},bulk.MaxWireBytes);if e!=nil{t.Fatal(e)}
 if _,e=store.PreserveBulk(ctx,bytes.NewReader(payload),p);e!=nil{t.Fatal(e)}
 key,e:=sensoringest.ReadyKey(sensor.SensorID,sensoringest.Stream(family),d.BatchID);if e!=nil{t.Fatal(e)}
 if _,e=commitRelationalAWirelessDirectFixture[T](ctx,a,ready,key,sensor,1);e!=nil{t.Fatal(e)}
 if e=verifyAndPublishStageWireless[T](ctx,v,ready,root,key,sensor,1);e!=nil{t.Fatal(e)}
 meta,e:=sensoringest.ReadReadyReceipt(ready,key);if e!=nil{t.Fatal(e)}
 _,plan,e:=wirelessOriginalPlan[T](ready,key,sensor);if e!=nil{t.Fatal(e)}
 bproof,e:=sensoringest.ReadCorrelationVerificationProof(root,key,meta);if e!=nil{t.Fatal(e)}
 pin:=strings.TrimSuffix(string(bproof),"\n")
 attempt:=func(missing bool){
  t.Helper();tx,x:=conn.Begin(ctx);if x!=nil{t.Fatal(x)};defer tx.Rollback(ctx)
  if _,x=tx.Exec(ctx,"SELECT pg_advisory_xact_lock(hashtextextended($1,0))",retention.RetainedMaintenanceKey);x!=nil{t.Fatal(x)}
  if x=lockBulkOriginals(ctx,tx,[]sensorsor.BatchSQL{plan});x!=nil{t.Fatal(x)}
  if _,x=tx.Exec(ctx,"UPDATE pathfinder_c_retained.creation_floor SET first_day='2026-09-10'");x!=nil{t.Fatal(x)}
  q:="SELECT summarized,individual,expired,replay FROM pathfinder_c_retained.commit_wireless($1::uuid,$2)"
  var summary,individual,expiredN int64;var replay bool
  x=tx.QueryRow(ctx,q,plan.BatchUUID,pin).Scan(&summary,&individual,&expiredN,&replay)
  if missing{if !retention.IsRetainedPartitionMissing(x){t.Fatal("missing day not deferred",x)};return}
  if x!=nil||summary!=2||individual!=0||expiredN!=1||replay{t.Fatal(family,summary,individual,expiredN,replay,x)}
  if x=tx.QueryRow(ctx,q,plan.BatchUUID,pin).Scan(&summary,&individual,&expiredN,&replay);x!=nil||summary!=2||individual!=0||expiredN!=1||!replay{t.Fatal(family,summary,individual,expiredN,replay,x)}
  var source,kept,expiredReports int64
  if x=tx.QueryRow(ctx,"SELECT source_reports,represented_reports,expired_reports FROM pathfinder_c_retained.wireless_reports WHERE batch_id=$1::uuid",plan.BatchUUID).Scan(&source,&kept,&expiredReports);x!=nil||source!=140||kept!=40||expiredReports!=100{t.Fatal(family,source,kept,expiredReports,x)}
  parent:=map[string]string{"wifi":"sensor_wifi_window","bluetooth_classic":"sensor_bt_classic_window","bluetooth_le":"sensor_ble_window"}[family]
  var rows,records,reports int64
  if x=tx.QueryRow(ctx,"SELECT count(*),coalesce(sum(source_records),0)::bigint,coalesce(sum(report_count),0)::bigint FROM pathfinder_c_retained."+parent+" WHERE cohort_day=$1::date",eligible.Format("2006-01-02")).Scan(&rows,&records,&reports);x!=nil||rows!=1||records!=2||reports!=40{t.Fatal(family,rows,records,reports,x)}
  disposition,x:=readCommittedDisposition(ctx,tx,meta,key,contract,sensor,pin,plan.BatchUUID)
  if x!=nil||disposition.SummarizedRecords!=2||disposition.ExpiredRecords!=1||disposition.SourceReports!=140||disposition.RetainedReports!=40||disposition.ExpiredReports!=100{t.Fatal(disposition,x)}
 }
 attempt(true)
 provisionWirelessTerminalFixture(t,ctx,conn,family,eligible)
 attempt(false)
}
