package sensorc1

import(
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/retention"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
 v7 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv7"
 protocol "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationprotocol"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
 "github.com/jackc/pgx/v5"
)

type terminalLifecycleInput struct{
 stream sensoringest.Stream
 version,aParent string
 old,current []byte
 individual bool
 reports bool
}

func terminalWirelessPayload[T w.Facts](t *testing.T,r w.Record[T],day time.Time,count int64)[]byte{
 t.Helper()
 r.WindowStartNS=day.UnixNano();r.FirstNS=r.WindowStartNS+1;r.LastNS=r.FirstNS+1;r.Count=count
 raw,e:=w.Encode(r);if e!=nil{t.Fatal(e)}
 return append(raw,'\n')
}

// Exercise all families through the same runtime dispatch and exact B/C
// handoff, not owner-only SQL calls. No actual host deployment required.
func TestRelationalTerminalLifecyclePostgres(t *testing.T){
 dsn:=os.Getenv("PF_A_STAGE_DSN");if dsn==""{t.Skip("disposable fixture required")}
 ctx,cancel:=context.WithTimeout(context.Background(),180*time.Second);defer cancel()
 admin,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer admin.Close(context.Background())
 // Match deployed ownership: native partitions are created by the
 // maintenance identity, not by the disposable database administrator.
 maintenance,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer maintenance.Close(context.Background())
 if _,e=maintenance.Exec(ctx,"SET ROLE pf_retained_maintenance");e!=nil{t.Fatal(e)}
 old:=time.Date(2026,9,2,12,0,0,0,time.UTC)
 current:=time.Date(2026,12,9,12,0,0,0,time.UTC)
 wired:=LiveSensor{SensorID:sensorID,SensorUUID:sensorUUID}
 wireless:=LiveSensor{SensorID:"wireless-original-fixture",SensorUUID:"00000000-0000-0000-0000-000000000011"}
 line:=func(raw string)[]byte{return append([]byte(raw),'\n')}
 inputs:=[]terminalLifecycleInput{
 {stream:sensoringest.Conntrack,version:"1",aParent:"sensor_conntrack_event",old:line(strings.Replace(`{"schema_version":"1","record_type":"conntrack_event","observed_at":"2026-11-20T10:00:00Z","timestamp_source":"userspace_receive","event_type":"new","id":42,"original":{"protocol":"tcp","protocol_number":6,"source_ip":"192.0.2.1","destination_ip":"192.0.2.2","source_port":12345,"destination_port":443},"reply":{},"original_counters":{"present":true,"packets":18446744073709551615,"bytes":0},"reply_counters":{},"unreplied":true}`,"2026-11-20T10:00:00Z",old.Format(time.RFC3339),1)),current:line(strings.Replace(`{"schema_version":"1","record_type":"conntrack_event","observed_at":"2026-11-20T10:00:00Z","timestamp_source":"userspace_receive","event_type":"new","id":42,"original":{"protocol":"tcp","protocol_number":6,"source_ip":"192.0.2.1","destination_ip":"192.0.2.2","source_port":12345,"destination_port":443},"reply":{},"original_counters":{"present":true,"packets":18446744073709551615,"bytes":0},"reply_counters":{},"unreplied":true}`,"2026-11-20T10:00:00Z",current.Format(time.RFC3339),1)),individual:true},
 {stream:sensoringest.Identity,version:"1",aParent:"sensor_identity_snapshot",old:line(strings.Replace(`{"schema_version":"1","record_type":"endpoint_identity_snapshot","observed_at":"2026-11-20T10:00:00Z","expected_interval_seconds":60,"source":"dnsmasq","source_path":"/run/dnsmasq","endpoints":[{"ip":"192.0.2.3","mac":"aa:bb:cc:dd:ee:ff","hostname":"test","fqdn":"test.example","lease_expires_at":"2026-11-20T11:00:00.123456789Z"}]}`,"2026-11-20T10:00:00Z",old.Format(time.RFC3339),1)),current:line(strings.Replace(`{"schema_version":"1","record_type":"endpoint_identity_snapshot","observed_at":"2026-11-20T10:00:00Z","expected_interval_seconds":60,"source":"dnsmasq","source_path":"/run/dnsmasq","endpoints":[{"ip":"192.0.2.3","mac":"aa:bb:cc:dd:ee:ff","hostname":"test","fqdn":"test.example","lease_expires_at":"2026-11-20T11:00:00.123456789Z"}]}`,"2026-11-20T10:00:00Z",current.Format(time.RFC3339),1)),individual:true},
 {stream:sensoringest.Health,version:"2",aParent:"sensor_health",old:line(strings.Replace(`{"schema_version":"2","record_type":"sensor_health","observed_at":"2026-11-20T10:00:00Z","expected_interval_seconds":60,"capture":{"started_at":"2026-11-20T09:00:00.123456789Z","interfaces":[{"interface":"br0","kernel_drops":42}]},"conntrack":{"started_at":"2026-11-20T09:00:00Z"},"identity":{"snapshots_written":5},"storage":{"stats":{"active_bytes":123}},"producer_lifecycle":[{"stream":"observations","state":"running","since":"2026-11-20T09:00:00.123456789Z","pressure_retries":8}]}`,"2026-11-20T10:00:00Z",old.Format(time.RFC3339),1)),current:line(strings.Replace(`{"schema_version":"2","record_type":"sensor_health","observed_at":"2026-11-20T10:00:00Z","expected_interval_seconds":60,"capture":{"started_at":"2026-11-20T09:00:00.123456789Z","interfaces":[{"interface":"br0","kernel_drops":42}]},"conntrack":{"started_at":"2026-11-20T09:00:00Z"},"identity":{"snapshots_written":5},"storage":{"stats":{"active_bytes":123}},"producer_lifecycle":[{"stream":"observations","state":"running","since":"2026-11-20T09:00:00.123456789Z","pressure_retries":8}]}`,"2026-11-20T10:00:00Z",current.Format(time.RFC3339),1)),individual:true},
 }
 udp:=func(at time.Time)[]byte{
  o:=v5.New();o.SensorID=wired.SensorID;o.ObservedAt=at
  o.Observed.Network.Protocol="udp";o.Observed.Network.Family="ipv4"
  o.Observed.Network.SourceIP="192.0.2.1";o.Observed.Network.DestinationIP="192.0.2.2"
  o.Observed.Transport.SourcePort=12345;o.Observed.Transport.DestinationPort=12346
  raw,x:=retainedFixtureV7(o);if x!=nil{t.Fatal(x)};return append(raw,'\n')
 }
 lldp:=func(at time.Time)[]byte{
  rec:=v6.Record{SchemaVersion:v6.Version,SensorID:wired.SensorID,Kind:"other_l2",Ethernet:v5.Ethernet{EtherType:"lldp"}}
  raw,x:=v7.AppendNative(nil,&rec,protocol.FrameProtocols{State:protocol.Complete,LLDP:&protocol.LLDP{State:protocol.Truncated,TLVs:[]protocol.LLDPTLV{}}},at.Add(time.Second));if x!=nil{t.Fatal(x)};return append(raw,'\n')
 }
 inputs=append(inputs,terminalLifecycleInput{stream:sensoringest.Observations,version:"7",aParent:"sensor_observation",old:append(udp(old),lldp(old)...),current:append(udp(current),lldp(current)...)})
 ssid:="4c6162";address:="001122334455"
 wifi:=w.WiFiRecord{SchemaVersion:1,SensorID:wireless.SensorID,CaptureInstance:"terminal",InterfaceName:"wlan0",CaptureMethod:"passive_frame",TimestampSource:"driver_clock",Kind:"beacon",DecodeState:"complete",WindowSeconds:300,Facts:w.WiFiFacts{SSIDHex:&ssid,PairwiseCiphers:[]string{"000fac04","000fac04"}}}
 classic:=w.ClassicRecord{SchemaVersion:1,SensorID:wireless.SensorID,CaptureInstance:"terminal",InterfaceName:"hci0",CaptureMethod:"active_discovery",TimestampSource:"api_report",Kind:"inquiry_result",DecodeState:"complete",WindowSeconds:300,Facts:w.ClassicFacts{Address:&w.Address{Kind:"classic_bdaddr",ValueHex:&address}}}
 le:=w.LERecord{SchemaVersion:1,SensorID:wireless.SensorID,CaptureInstance:"terminal",InterfaceName:"hci0",CaptureMethod:"passive_report",TimestampSource:"api_report",Kind:"advertisement",DecodeState:"complete",WindowSeconds:300,Facts:w.LEFacts{Address:&w.Address{Kind:"public",ValueHex:&address},Services:[]w.ServiceUUID{{Width:16,BytesHex:"180f"},{Width:16,BytesHex:"180f"}}}}
 inputs=append(inputs,
  terminalLifecycleInput{stream:"wifi",version:"1",aParent:"sensor_wifi_observation",old:terminalWirelessPayload(t,wifi,old,100),current:terminalWirelessPayload(t,wifi,current,40),reports:true},
  terminalLifecycleInput{stream:"bluetooth_classic",version:"1",aParent:"sensor_bt_classic_observation",old:terminalWirelessPayload(t,classic,old,100),current:terminalWirelessPayload(t,classic,current,40),reports:true},
  terminalLifecycleInput{stream:"bluetooth_le",version:"1",aParent:"sensor_ble_observation",old:terminalWirelessPayload(t,le,old,100),current:terminalWirelessPayload(t,le,current,40),reports:true})
 // Test-only floor advance at the end of the disposable CI database.
 // Runtime C has no permission to alter the floor or create cohorts.
 if _,e=admin.Exec(ctx,"UPDATE pathfinder_c_retained.creation_floor SET first_day=greatest(first_day,'2026-09-10'::date)");e!=nil{t.Fatal(e)}
 var contract string
 if e=admin.QueryRow(ctx,"SELECT pathfinder_c_retained.retained_contract()").Scan(&contract);e!=nil{t.Fatal(e)}
 for _,in:=range inputs{t.Run(string(in.stream),func(t *testing.T){
  sensor:=wired;if in.reports{sensor=wireless}
  // First run the mixed original while its eligible partition is absent.
  // Then run an all-expired original through the same authorities.
  for _,allExpired:=range []bool{false,true}{
   name:="mixed";if allExpired{name="expired"}
   t.Run(name,func(t *testing.T){
    ready,broot,croot:=t.TempDir(),t.TempDir(),t.TempDir()
    for _,p:=range []string{ready,broot,croot}{if e:=os.Chmod(p,0750);e!=nil{t.Fatal(e)}}
    store,e:=sensoringest.OpenReadyCustodyV7Wireless(ready);if e!=nil{t.Fatal(e)}
    if e=store.EnableCorrelationRetirementCandidate(sensoringest.CorrelationRetirementConfig{BRoot:broot,CRoot:croot,ContractSHA256:contract});e!=nil{t.Fatal(e)}
    payload:=append([]byte(nil),in.old...);if !allExpired{payload=append(payload,in.current...)}
    batch:=sensoringest.Batch{SensorID:sensor.SensorID,Stream:in.stream,SchemaVersion:in.version,BatchID:"terminal-runtime-"+string(in.stream)+"-"+name,Payload:payload}
    count:=bytes.Count(payload,[]byte{'\n'})
    persist:=func()bool{
     t.Helper()
     if !in.reports&&in.stream!=sensoringest.Observations{
      r,x:=store.Preserve(batch);if x!=nil{t.Fatal(x)};return r.AlreadyPreserved
     }
     sum:=sha256.Sum256(payload);h:=hex.EncodeToString(sum[:])
     desc:=bulk.Descriptor{SensorID:sensor.SensorID,Stream:string(in.stream),SchemaVersion:in.version,BatchID:batch.BatchID,PayloadSHA256:h,PayloadBytes:len(payload),RecordCount:count,Encoding:"identity",EncodedSHA256:h,EncodedBytes:len(payload)}
     p,x:=bulk.BuildPlan(bulk.Manifest{Members:[]bulk.Descriptor{desc}},bulk.MaxWireBytes);if x!=nil{t.Fatal(x)}
     result,x:=store.PreserveBulk(ctx,bytes.NewReader(payload),p);if x!=nil{t.Fatal(x)}
     _=result
     key,x:=sensoringest.ReadyKey(sensor.SensorID,in.stream,batch.BatchID);if x!=nil{t.Fatal(x)}
     retired,x:=sensoringest.RetiredComplete(ready,key);if x!=nil{t.Fatal(x)};return retired
    }
    persist()
    key,e:=sensoringest.ReadyKey(sensor.SensorID,in.stream,batch.BatchID);if e!=nil{t.Fatal(e)}
    meta,e:=sensoringest.ReadReadyReceipt(ready,key);if e!=nil{t.Fatal(e)}
    opts:=relationalDispatchOptions{ReadyRoot:ready,BRoot:broot,CRoot:croot,Contract:contract,MaxRecords:1,MaxBytes:liveProjectionSourceBytes,WirelessRecords:1}
    states:=map[relationalStageRole]string{relationalRoleA:t.TempDir(),relationalRoleB:t.TempDir(),relationalRoleC:t.TempDir()}
    scan:=func(role relationalStageRole)LiveProgress{return scanRetainedFixture(t,dsn,opts,role,sensor,states[role])}
    if p:=scan(relationalRoleA);p.Completed!=1||p.Records!=int64(count){t.Fatal("A",p)}
    if p:=scan(relationalRoleB);p.Completed!=1||p.Records!=int64(count){t.Fatal("B",p)}
    if n,e:=store.ReapVerified(broot);e!=nil||n!=0{t.Fatal("B-only retirement",n,e)}
    rc,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer rc.Close(context.Background())
    if _,e=rc.Exec(ctx,"SET ROLE pf_retained_reclaim");e!=nil{t.Fatal(e)}
    reclaim,e:=prepareRelationalAReclaimer(ctx,rc);if e!=nil{t.Fatal(e)}
    if _,e=reclaim.reclaim(ctx,ready,broot,croot,key,contract,sensor);e==nil{t.Fatal("reclaim before C")}
    if !allExpired{
     if p:=scan(relationalRoleC);p.Completed!=0||p.Deferred!=1{t.Fatal("missing partition",p)}
     spaces:=map[string]retention.Tier{"pg_default":retention.Fast,"pf_fixture_warm":retention.Warm,"pf_fixture_cold":retention.Cold}
     if _,e=retention.ProvisionRetainedDay(ctx,maintenance,spaces,string(in.stream),current.UTC().Truncate(24*time.Hour));e!=nil{t.Fatal(e)}
    }
    if p:=scan(relationalRoleC);p.Completed!=1||p.Records!=int64(count){t.Fatal("C",p)}
    if p:=scan(relationalRoleC);p.Completed!=0||p.Records!=0{t.Fatal("C repeated work",p)}
    proof,e:=sensoringest.ReadCorrelationCompletion(croot,key,meta,contract);if e!=nil{t.Fatal(e)}
    expected:=sensoringest.CorrelationDisposition{ExpiredRecords:int64(bytes.Count(in.old,[]byte{'\n'}))}
    if !allExpired{
     if in.individual{expected.IndividualRecords=1}else if in.reports{expected.SummarizedRecords=1}else{expected.IndividualRecords=1;expected.SummarizedRecords=1}
    }
    if in.reports{expected.SourceReports=100;expected.ExpiredReports=100;if !allExpired{expected.SourceReports=140;expected.RetainedReports=40}}
    if proof.CorrelationDisposition!=expected{t.Fatal("terminal proof",proof.CorrelationDisposition,expected)}
    retire:=func(){t.Helper();if n,e:=store.ReapVerified(broot);e!=nil||n!=1{t.Fatal("retirement",n,e)}}
    gc:=func(side string,want int){
     t.Helper()
     conn,x:=pgx.Connect(ctx,dsn);if x!=nil{t.Fatal(x)};defer conn.Close(context.Background())
     if _,x=conn.Exec(ctx,"SET ROLE "+pgx.Identifier{"pf_retained_"+side}.Sanitize());x!=nil{t.Fatal(x)}
     cursor:=relationalProofGC{};defer cursor.close()
     progress,x:=cursor.pass(ctx,conn,LiveOptions{Side:side,Sensor:sensor},opts,1)
     if x!=nil||progress.Examined>1||progress.Removed!=want{t.Fatal(side,progress,x)}
    }
    gc("b",0);gc("c",0)
    if allExpired{retire();gc("b",0);gc("c",0)}
    // Exercise the adaptive worker path with a deliberately closed
    // connection. The replacement must revalidate the same database.
    broken,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)}
    if e=broken.Close(ctx);e!=nil{t.Fatal(e)}
    opens:=0
    worker:=&adaptiveReclaimWorker{a:&relationalAReclaimer{conn:broken},open:func(c context.Context)(*relationalAReclaimer,error){
     opens++
     conn,x:=pgx.Connect(c,dsn);if x!=nil{return nil,x}
     if _,x=conn.Exec(c,"SET ROLE pf_retained_reclaim");x!=nil{conn.Close(c);return nil,x}
     return prepareRelationalAReclaimer(c,conn)
    }}
    defer worker.close()
    item:=relationalReclaimItem{sensorUUID:sensor.SensorUUID,stream:string(in.stream),wire:batch.BatchID,reference:receiverBatchReference(key),committed:true}
    pass,e:=worker.run(ctx,LiveOptions{Sensor:sensor},opts,item,30*time.Second)
    if e!=nil||pass.Completed!=1||pass.Records!=int64(count)||pass.Replayed!=0||opens!=1{t.Fatal("adaptive A reclaim",pass,opens,e)}
    if !allExpired{gc("b",0);gc("c",0);retire()}
    cleaned,e:=reclaim.reclaim(ctx,ready,broot,croot,key,contract,sensor);if e!=nil||cleaned.Removed!=0||!cleaned.Replay{t.Fatal("reclaim replay",cleaned,e)}
    batchUUID:=sensorsor.ID("receiver-live-batch-v1",sensor.SensorUUID,string(in.stream),batch.BatchID)
    var remaining int64
    if e=admin.QueryRow(ctx,"SELECT count(*) FROM pathfinder_a_stage."+in.aParent+" WHERE batch_id=$1::uuid",batchUUID).Scan(&remaining);e!=nil||remaining!=0{t.Fatal("A still holds source",remaining,e)}
    // Both cleanup orders are independent. No external proof is
    // needed for receiver replay after the owners remove their files.
    if allExpired{gc("c",1);gc("b",1)}else{gc("b",1);gc("c",1)}
    gc("b",0);gc("c",0)
    if _,e=os.Stat(filepath.Join(broot,key+sensoringest.CorrelationVerificationSuffix));!os.IsNotExist(e){t.Fatal("B proof survived",e)}
    if _,e=os.Stat(filepath.Join(croot,key+sensoringest.CorrelationCompletionSuffix));!os.IsNotExist(e){t.Fatal("C proof survived",e)}
    if !persist(){t.Fatal("retired replay not recognized")}
    if _,e=os.Stat(filepath.Join(ready,key+".ndjson"));!os.IsNotExist(e){t.Fatal("retired payload resurrected",e)}
   })
  }
  if os.Getenv("PF_A_SLOT_LAB")=="1"{t.Run("slot-native",func(t *testing.T){exerciseNativeSlotFamily(t,ctx,dsn,admin,contract,sensor,in)})}
 })}
}
