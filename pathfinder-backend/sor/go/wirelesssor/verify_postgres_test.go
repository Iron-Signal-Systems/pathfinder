package wirelesssor

import (
 "context"
 "os"
 "testing"
 "time"

 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
 "github.com/jackc/pgx/v5"
)

const classicBatch="00000000-0000-0000-0000-000000000004"
const leBatch="00000000-0000-0000-0000-000000000005"

func rawRecord[T w.Facts](t *testing.T,r w.Record[T])[]byte{
 t.Helper();x,e:=w.Encode(r);if e!=nil{t.Fatal(e)};return x
}
func writeFixture[T w.Facts](t *testing.T,ctx context.Context,tx pgx.Tx,b string,raw [][]byte){
 t.Helper();a,e:=NewWindow[T](sensor,b,"wireless-test",1);if e!=nil{t.Fatal(e)}
 for i,x:=range raw{if e=a.Append(int64(i+1),x);e!=nil{t.Fatal(e)}}
 if e=a.WriteCandidate(ctx,tx);e!=nil{t.Fatal(e)}
}
func verifyFixture[T w.Facts](ctx context.Context,c *pgx.Conn,b string,raw [][]byte)error{
 tx,e:=c.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.RepeatableRead,AccessMode:pgx.ReadOnly});if e!=nil{return e};defer tx.Rollback(context.Background())
 v,e:=NewVerifyCandidateBatch[T](ctx,tx,sensor,b,"wireless-test",int64(len(raw)));if e!=nil{return e}
 // Deliberately read smaller windows than A, to avoid coupling its
 // projection boundaries to B's comparison.
 for _,x:=range raw{if e=v.VerifyWindow(ctx,[][]byte{x});e!=nil{return e}}
 return v.Finish(ctx)
}
func TestPostgresIndependentReadback(t *testing.T){
 dsn:=os.Getenv("PATHFINDER_WIRELESS_TEST_DSN");if dsn==""{t.Skip("disposable PostgreSQL CI fixture required")}
 ctx,cancel:=context.WithTimeout(context.Background(),60*time.Second);defer cancel()
 c,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer c.Close(context.Background())
 var db string;var n int64
 if e=c.QueryRow(ctx,"SELECT current_database(),(SELECT count(*) FROM pathfinder.sensor_batch)").Scan(&db,&n);e!=nil||db!="pathfinder_c1_clone"||n!=0{t.Fatalf("disposable empty CI fixture required: %s %d %v",db,n,e)}
 tx,e:=c.Begin(ctx);if e!=nil{t.Fatal(e)};defer tx.Rollback(context.Background())
 run:=func(q string,args ...any){t.Helper();if _,e:=tx.Exec(ctx,q,args...);e!=nil{t.Fatal(e)}}
 run("INSERT INTO pathfinder.sensor(sensor_id,sensor_key,sensor_type,display_name) VALUES($1::text::uuid,'wireless-test','fixture','Wireless fixture')",sensor)
 // Save the exact original constraints for cleanup; the staged schema
 // itself never permits wireless originals. Only this fixture does.
 run("ALTER TABLE pathfinder.sensor_batch DROP CONSTRAINT sensor_batch_stream_check")
 run("ALTER TABLE pathfinder.sensor_batch DROP CONSTRAINT sensor_batch_wire_schema_v6_check")
 for _,x:=range []struct{id,stream,prefix string;count int}{{batch,"wifi","sensor_wifi",2},{classicBatch,"bluetooth_classic","sensor_bt_classic",1},{leBatch,"bluetooth_le","sensor_ble",1}}{
  run("INSERT INTO pathfinder.sensor_batch(batch_id,sensor_id,stream,wire_batch_id,schema_version,payload_sha256,payload_bytes,record_count,preserved_at,custody_reference,first_observed_at,last_observed_at) VALUES($1::text::uuid,$2::text::uuid,$3,'test','1',repeat('a',64),1,$4,now(),'fixture','1970-01-01','1970-01-01')",x.id,sensor,x.stream,x.count)
  run("CREATE TABLE pathfinder."+x.prefix+"_b_fixture PARTITION OF pathfinder."+x.prefix+"_observation FOR VALUES FROM ('1970-01-01') TO ('1970-01-02')")
 }
 x:=wifi();x.Facts.BSSID=ptr("02:11:22:33:44:55");x.Facts.AdvertisedChannel=ptr(uint8(36));x.Facts.CapabilityBits=ptr(uint16(65535))
 x.Facts.AKMSuites=[]string{};x.Facts.IEDescriptors=[]w.IEDescriptor{{ElementID:255,ExtensionID:ptr(uint8(1)),DeclaredLength:2,DecodeState:"complete"}}
 x.RSSI=&w.Measurement{Count:3000,MinimumDBM:-72,MaximumDBM:-66,SumDBM:-207000}
 wr:=[][]byte{rawRecord(t,x)}
 x.Facts.SSIDHex=nil;x.Facts.PairwiseCiphers=nil;x.FirstNS=3;x.LastNS=4
 wr=append(wr,rawRecord(t,x))
 cr:=w.ClassicRecord{SchemaVersion:1,SensorID:"wireless-test",CaptureInstance:"epoch",InterfaceName:"hci0",CaptureMethod:"active_discovery",TimestampSource:"api_report",Kind:"extended_inquiry_result",DecodeState:"complete",WindowSeconds:300,Count:1,FirstNS:7,LastNS:7,
 Facts:w.ClassicFacts{Address:&w.Address{Kind:"classic_bdaddr",ValueHex:ptr("001122334455")},NameHex:ptr(""),ClassOfDevice:ptr(uint32(16777215)),Services:[]w.ServiceUUID{{Width:16,BytesHex:"180f"},{Width:16,BytesHex:"180f"}},EIRDescriptors:[]w.ADDescriptor{}}}
 lr:=w.LERecord{SchemaVersion:1,SensorID:"wireless-test",CaptureInstance:"epoch",InterfaceName:"hci1",CaptureMethod:"passive_report",TimestampSource:"api_report",Kind:"advertisement",DecodeState:"complete",WindowSeconds:300,Count:2,FirstNS:8,LastNS:9,
 Facts:w.LEFacts{Address:&w.Address{Kind:"platform_id",ValueHex:ptr("001122334455"),Namespace:ptr("fixture-os")},Appearance:ptr(uint16(0)),Flags:ptr(uint8(255)),Services:[]w.ServiceUUID{{Width:128,BytesHex:"00112233445566778899aabbccddeeff"}},ManufacturerIDs:[]uint16{65535,65535},ADDescriptors:[]w.ADDescriptor{{ADType:255,DeclaredLength:12,DecodeState:"partial"}}}}
 classic:=[][]byte{rawRecord(t,cr)};le:=[][]byte{rawRecord(t,lr)}
 writeFixture[w.WiFiFacts](t,ctx,tx,batch,wr)
 writeFixture[w.ClassicFacts](t,ctx,tx,classicBatch,classic)
 writeFixture[w.LEFacts](t,ctx,tx,leBatch,le)
 if e=tx.Commit(ctx);e!=nil{t.Fatal(e)}
 // CI database is discarded after this job. Also restore committed fixture
 // state on normal or failed assertions, never leave relaxed admission.
 defer func(){
  cleanup,cancel:=context.WithTimeout(context.Background(),20*time.Second);defer cancel()
  q:=`DROP TABLE pathfinder.sensor_wifi_b_fixture,pathfinder.sensor_bt_classic_b_fixture,pathfinder.sensor_ble_b_fixture;
  DELETE FROM pathfinder.sensor_wifi_fact;DELETE FROM pathfinder.sensor_bt_classic_fact;DELETE FROM pathfinder.sensor_ble_fact;
  DELETE FROM pathfinder.sensor_batch WHERE sensor_id='00000000-0000-0000-0000-000000000001';
  DELETE FROM pathfinder.sensor WHERE sensor_id='00000000-0000-0000-0000-000000000001';
  ALTER TABLE pathfinder.sensor_batch ADD CONSTRAINT sensor_batch_stream_check CHECK(stream IN ('observations','conntrack','identity','health'));
  ALTER TABLE pathfinder.sensor_batch ADD CONSTRAINT sensor_batch_wire_schema_v6_check CHECK((stream='observations' AND schema_version IN ('5','6')) OR (stream IN ('conntrack','identity') AND schema_version='1') OR (stream='health' AND schema_version='2'));`
  if _,e:=c.Exec(cleanup,q);e!=nil{t.Errorf("fixture cleanup: %v",e)}
 }()
 if e=verifyFixture[w.WiFiFacts](ctx,c,batch,wr);e!=nil{t.Fatal("wifi readback",e)}
 if e=verifyFixture[w.ClassicFacts](ctx,c,classicBatch,classic);e!=nil{t.Fatal("classic readback",e)}
 if e=verifyFixture[w.LEFacts](ctx,c,leBatch,le);e!=nil{t.Fatal("LE readback",e)}
 mutate:=func(q string){t.Helper();if _,e:=c.Exec(ctx,q);e!=nil{t.Fatal(e)}}
 mutate("UPDATE pathfinder.sensor_wifi_observation SET report_count=3001 WHERE source_ordinal=1")
 if e=verifyFixture[w.WiFiFacts](ctx,c,batch,wr);e==nil{t.Fatal("modified count accepted")}
 mutate("UPDATE pathfinder.sensor_wifi_observation SET report_count=3000 WHERE source_ordinal=1")
 mutate("INSERT INTO pathfinder.sensor_wifi_suite(fact_id,kind,ordinal,selector) SELECT fact_id,'pairwise',2,decode('000fac04','hex') FROM pathfinder.sensor_wifi_fact WHERE pairwise_cipher_count=2")
 if e=verifyFixture[w.WiFiFacts](ctx,c,batch,wr);e==nil{t.Fatal("extra child accepted")}
 mutate("DELETE FROM pathfinder.sensor_wifi_suite WHERE ordinal=2")
 mutate("DELETE FROM pathfinder.sensor_bt_classic_service WHERE ordinal=1")
 if e=verifyFixture[w.ClassicFacts](ctx,c,classicBatch,classic);e==nil{t.Fatal("missing child accepted")}
 mutate("UPDATE pathfinder.sensor_ble_fact SET address_namespace='wrong-os'")
 if e=verifyFixture[w.LEFacts](ctx,c,leBatch,le);e==nil{t.Fatal("modified namespace accepted")}
 // An unexpected source row outside the original ordinal range must
 // fail final count, not pass merely because expected rows match.
 mutate("INSERT INTO pathfinder.sensor_wifi_observation(cohort_day,observation_id,sensor_id,batch_id,source_ordinal,window_start_ns,window_seconds,first_ns,last_ns,report_count,capture_instance,interface_name,capture_method,timestamp_source,kind,decode_state,fact_id) SELECT cohort_day,'00000000-0000-0000-0000-000000000009',sensor_id,batch_id,99,window_start_ns,window_seconds,first_ns,last_ns,report_count,capture_instance,interface_name,capture_method,timestamp_source,kind,decode_state,fact_id FROM pathfinder.sensor_wifi_observation WHERE source_ordinal=1")
 if e=verifyFixture[w.WiFiFacts](ctx,c,batch,wr);e==nil{t.Fatal("extra source row accepted")}
}
