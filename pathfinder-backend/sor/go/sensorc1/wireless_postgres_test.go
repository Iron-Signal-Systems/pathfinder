package sensorc1

import(
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "os"
 "path/filepath"
 "reflect"
 "testing"
 "time"
 "github.com/jackc/pgx/v5"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/retention"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wireless"
)
func preserveWirelessFixture(t *testing.T,ctx context.Context,dir string,sensor LiveSensor,stream string)(string,sensoringest.ReadyReceipt){
 t.Helper()
 store,e:=sensoringest.OpenReadyCustodyWireless(dir);if e!=nil{t.Fatal(e)}
 past:=time.Now().UTC().AddDate(0,0,-4)
 at:=time.Date(past.Year(),past.Month(),past.Day(),12,0,0,123,time.UTC)
 var raw []byte
 for i:=0;i<3;i++{
  when:=at.Add(time.Duration(i)*time.Second)
  if stream=="wifi"{
   r:=wireless.WiFiRecord{SchemaVersion:"1",RecordType:"wifi_bss_cache",SensorID:sensor.SensorID,BootID:"boot-1",AcquisitionID:"cycle-1",Interface:"wlan0",Evidence:wireless.WiFiBSS{InterfaceIndex:2,ReadAt:when,Source:"nl80211_bss_cache",BSSID:"02:00:00:00:00:01",RawBSSHex:"0a0001000200000000010000",InformationElements:&wireless.WiFiElements{RawHex:"000161",State:"complete",Values:[]wireless.WiFiElement{{ID:0,ValueHex:"61"}}}}}
   raw,e=wireless.AppendWiFi(raw,r)
  }else{
   r:=wireless.BluetoothRecord{SchemaVersion:"1",RecordType:"bluetooth_discovery",SensorID:sensor.SensorID,BootID:"boot-1",AcquisitionID:"event-1",Evidence:wireless.BluetoothDiscovery{Controller:0,ObservedAt:when,TimestampSource:"userspace_receive",Source:"linux_mgmt_device_found",Address:"02:00:00:00:00:02",AddressType:2,Transport:"le",RSSIRaw:127,EIRHex:"020106020106",Elements:[]wireless.BluetoothElement{{Type:1,ValueHex:"06"},{Type:1,ValueHex:"06"}},ElementState:"complete"}}
   raw,e=wireless.AppendBluetooth(raw,r)
  }
  if e!=nil{t.Fatal(e)}
  raw=append(raw,'\n')
 }
 h:=sha256.Sum256(raw);sum:=hex.EncodeToString(h[:]);batch:="radio-fixture-"+stream
 p,e:=bulk.BuildPlan(bulk.Manifest{Members:[]bulk.Descriptor{{SensorID:sensor.SensorID,Stream:stream,SchemaVersion:"1",BatchID:batch,PayloadSHA256:sum,PayloadBytes:len(raw),RecordCount:3,Encoding:"identity",EncodedSHA256:sum,EncodedBytes:len(raw)}}},bulk.MaxWireBytes);if e!=nil{t.Fatal(e)}
 if _,e=store.PreserveBulk(ctx,bytes.NewReader(raw),p);e!=nil{t.Fatal(e)}
 key,e:=sensoringest.ReadyKey(sensor.SensorID,sensoringest.Stream(stream),batch);if e!=nil{t.Fatal(e)}
 meta,e:=sensoringest.ReadReadyReceipt(dir,key);if e!=nil{t.Fatal(e)}
 return key,meta
}
func TestWirelessProjection(t *testing.T){
 dir:=t.TempDir();if e:=os.Chmod(dir,0750);e!=nil{t.Fatal(e)}
 sensor:=LiveSensor{SensorID:sensorID,SensorUUID:sensorUUID}
 for _,stream:=range []string{"wifi","bluetooth"}{
  key,meta:=preserveWirelessFixture(t,context.Background(),dir,sensor,stream)
  var a,b [][]any
  for _,independent:=range []bool{false,true}{
   plan,e:=prepareLiveRelational(context.Background(),dir,key,sensor,independent,2,liveProjectionSourceBytes,func(c liveProjectionChunk)error{
    table:=c.Evidence.Tables[sensorsor.WirelessBase(stream)]
    if table.RowCount()!=c.Evidence.Count||c.Evidence.Count>2{t.Fatal("window count")}
    if independent{b=append(b,table.NativeRows...)}else{a=append(a,table.NativeRows...)}
    return nil
   })
   if e!=nil||plan.Evidence.Count!=3||!plan.Evidence.First.Equal(meta.FirstObservedAt)||!plan.Evidence.Last.Equal(meta.LastObservedAt){t.Fatal(plan,e)}
  }
  if len(a)!=3||!reflect.DeepEqual(a,b){t.Fatal("independent original projection mismatch")}
 }
}
func TestWirelessLivePostgres(t *testing.T){
 dsn:=os.Getenv("PF_RETENTION_FIXTURE_DSN");if dsn==""{t.Skip("disposable PostgreSQL fixture not configured")}
 ctx,cancel:=context.WithTimeout(context.Background(),90*time.Second);defer cancel()
 admin,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer admin.Close(context.Background())
 var fixture bool
 if e=admin.QueryRow(ctx,"SELECT current_database()='pathfinder_c1_clone' AND (SELECT count(*) FROM pathfinder.sensor)=1 AND EXISTS(SELECT 1 FROM pathfinder.sensor WHERE sensor_key='retention-test')").Scan(&fixture);e!=nil||!fixture{t.Fatal("disposable fixture required",e)}
 sensor:=LiveSensor{SensorID:"retention-test"}
 if e=admin.QueryRow(ctx,"SELECT sensor_id::text FROM pathfinder.sensor WHERE sensor_key=$1",sensor.SensorID).Scan(&sensor.SensorUUID);e!=nil{t.Fatal(e)}
 connect:=func(role string)*pgx.Conn{
  c,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)}
  if _,e=c.Exec(ctx,"SET ROLE "+pgx.Identifier{role}.Sanitize());e!=nil{c.Close(ctx);t.Fatal(e)}
  return c
 }
 a:=connect("pf_v7_fixture_a");defer a.Close(context.Background())
 b:=connect("pf_v7_fixture_b");defer b.Close(context.Background())
 if _,e=b.Exec(ctx,"SET default_transaction_read_only=on");e!=nil{t.Fatal(e)}
 writer:=&LocalPGWriter{conn:a,relational:true}
 verifier:=&LocalPGVerifier{conn:b,relational:true,role:"pf_v7_fixture_b"}
 dir:=t.TempDir();if e=os.Chmod(dir,0750);e!=nil{t.Fatal(e)}
 proof:=filepath.Join(t.TempDir(),"proof");if e=os.Mkdir(proof,0750);e!=nil{t.Fatal(e)};if e=os.Chmod(proof,0750);e!=nil{t.Fatal(e)}
 store,e:=sensoringest.OpenReadyCustodyWireless(dir);if e!=nil{t.Fatal(e)}
 if e=store.EnableSoRRetirement(proof);e!=nil{t.Fatal(e)}
 if e=store.EnableWirelessRetirement();e!=nil{t.Fatal(e)}
 for _,stream:=range []string{"wifi","bluetooth"}{
  key,meta:=preserveWirelessFixture(t,ctx,dir,sensor,stream)
  if e=verifier.verifyLiveRelational(ctx,dir,key,sensor,2,4096);e!=errLiveOriginalNotCommitted{t.Fatal("B before A",e)}
  if _,e=writer.commitLiveRelational(ctx,dir,key,sensor,2,4096);e!=errWirelessPartitionPending{t.Fatal("A missing partition",e)}
  tiers:=map[string]retention.Tier{"pg_default":retention.Fast,"pf_retention_fixture_warm":retention.Warm,"pf_retention_fixture_cold":retention.Cold}
  at:=meta.FirstObservedAt.UTC();day:=time.Date(at.Year(),at.Month(),at.Day(),0,0,0,0,time.UTC)
  // No A-side DDL: the maintenance pass consumes the persisted request.
  if n,e:=retention.ProvisionWireless(ctx,admin,tiers,"pg_default",0);e!=nil||n<1{t.Fatal("provision wireless",n,e)}
  var waiting int
  if e=admin.QueryRow(ctx,"SELECT count(*) FROM pathfinder.sensor_wireless_demand WHERE stream=$1",stream).Scan(&waiting);e!=nil||waiting!=0{t.Fatal("wireless demand not settled",waiting,e)}
  for i:=0;i<2;i++{
   result,e:=writer.commitLiveRelational(ctx,dir,key,sensor,2,4096);if e!=nil{t.Fatal(stream,i,e)}
   if i==0&&result.NewRecords!=3||i==1&&result.ReplayedRecords!=3{t.Fatal(result)}
  }
  if e=verifier.verifyLiveRelational(ctx,dir,key,sensor,2,4096);e!=nil{t.Fatal(stream,"verify",e)}
  plan,e:=liveOriginalPlan(meta,key,sensor);if e!=nil{t.Fatal(e)}
  table:=pgx.Identifier{"pathfinder",sensorsor.WirelessBase(stream)}.Sanitize()
  if _,e=admin.Exec(ctx,"UPDATE "+table+" SET boot_id='tampered' WHERE batch_id=$1::uuid AND record_ordinal=2",plan.BatchUUID);e!=nil{t.Fatal(e)}
  if e=verifier.verifyLiveRelational(ctx,dir,key,sensor,2,4096);e==nil{t.Fatal("tampered wireless evidence accepted")}
  if _,e=admin.Exec(ctx,"UPDATE "+table+" SET boot_id='boot-1' WHERE batch_id=$1::uuid AND record_ordinal=2",plan.BatchUUID);e!=nil{t.Fatal(e)}
  if e=verifier.verifyLiveRelational(ctx,dir,key,sensor,2,4096);e!=nil{t.Fatal(e)}
  if _,e=os.Stat(filepath.Join(dir,key+".ndjson"));e!=nil{t.Fatal("original not retained",e)}
  if e=sensoringest.PublishVerificationProof(proof,key,meta);e!=nil{t.Fatal(e)}
  if n,e:=store.ReapVerified(proof);e!=nil||n!=1{t.Fatal("verified wireless reclamation",n,e)}
  if ok,e:=sensoringest.RetiredComplete(dir,key);e!=nil||!ok{t.Fatal("retired proof",ok,e)}
  if _,e=os.Stat(filepath.Join(dir,key+".ndjson"));!os.IsNotExist(e){t.Fatal("verified payload remains",e)}
  leaf:=sensorsor.WirelessBase(stream)+"_"+day.Format("20060102")
  for _,step:=range []struct{space string;policy retention.Policy}{
   {"pf_retention_fixture_warm",retention.Policy{FastDays:2,WarmCutoffDays:7,ColdExpirationDays:90}},
   {"pf_retention_fixture_cold",retention.Policy{FastDays:1,WarmCutoffDays:2,ColdExpirationDays:90}},
  }{
   if e=retention.Move(ctx,admin,dir,step.policy,tiers,retention.MoveRequest{Family:stream,Start:day,End:day.AddDate(0,0,1),TargetSpace:step.space},100);e!=nil{t.Fatal("wireless move",step.space,e)}
   var actual string
   if e=admin.QueryRow(ctx,"SELECT t.spcname::text FROM pg_class c JOIN pg_tablespace t ON t.oid=c.reltablespace WHERE c.relnamespace='pathfinder'::regnamespace AND c.relname=$1",leaf).Scan(&actual);e!=nil||actual!=step.space{t.Fatal("wireless placement",actual,e)}
   var count int
   if e=admin.QueryRow(ctx,"SELECT count(*) FROM "+table+" WHERE batch_id=$1::uuid",plan.BatchUUID).Scan(&count);e!=nil||count!=3{t.Fatal("move changed evidence",count,e)}
  }
 }
}
