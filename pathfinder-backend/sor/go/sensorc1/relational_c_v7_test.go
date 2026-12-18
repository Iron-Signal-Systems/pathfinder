package sensorc1
import(
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "os"
 "path/filepath"
 "strings"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/retention"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "testing"
 "time"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
 v7 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv7"
 protocol "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationprotocol"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
 "github.com/jackc/pgx/v5"
)
func TestRelationalCV7Postgres(t *testing.T){
 dsn:=os.Getenv("PF_A_STAGE_DSN");if dsn==""{t.Skip("disposable fixture required")}
 ctx:=context.Background();conn,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer conn.Close(ctx)
 var names []string
 if e=conn.QueryRow(ctx,"SELECT pathfinder_c_retained.v7_children()").Scan(&names);e!=nil{t.Fatal(e)}
 provisionObservationFixture(t,ctx,conn,time.Date(2026,12,7,0,0,0,0,time.UTC))
 sensor:=LiveSensor{SensorID:sensorID,SensorUUID:sensorUUID}
 a,e:=prepareRelationalAStage(ctx,conn);if e!=nil{t.Fatal(e)}
 bc,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer bc.Close(ctx)
 if _,e=bc.Exec(ctx,"SET ROLE pf_stage_test_b; SET default_transaction_read_only=on");e!=nil{t.Fatal(e)}
 v,e:=prepareRelationalBStage(ctx,bc);if e!=nil{t.Fatal(e)}
 c,e:=prepareRelationalCStage(ctx,conn);if e!=nil{t.Fatal(e)}
 ready,root,croot:=filepath.Join(t.TempDir(),"ready"),filepath.Join(t.TempDir(),"proof"),filepath.Join(t.TempDir(),"completion")
 for _,p:=range []string{ready,root,croot}{if e=os.Mkdir(p,0750);e!=nil{t.Fatal(e)}}
 store,e:=sensoringest.OpenReadyCustodyV7(ready);if e!=nil{t.Fatal(e)}
 day:=time.Date(2026,12,7,12,0,0,0,time.UTC);var raw []byte
 for i:=0;i<3;i++{
  rec:=v6.Record{SchemaVersion:v6.Version,SensorID:sensor.SensorID,Kind:"other_l2",Ethernet:v5.Ethernet{EtherType:"lldp"}}
  data,x:=v7.AppendNative(nil,&rec,protocol.FrameProtocols{State:protocol.Complete,LLDP:&protocol.LLDP{State:protocol.Truncated,TLVs:[]protocol.LLDPTLV{}}},day.Add(time.Duration(i)*time.Second));if x!=nil{t.Fatal(x)}
  raw=append(raw,data...);raw=append(raw,'\n')
 }
 sum:=sha256.Sum256(raw);digest:=hex.EncodeToString(sum[:])
 d:=bulk.Descriptor{SensorID:sensor.SensorID,Stream:"observations",SchemaVersion:"7",BatchID:"c-stage-v7",PayloadSHA256:digest,PayloadBytes:len(raw),RecordCount:3,Encoding:"identity",EncodedSHA256:digest,EncodedBytes:len(raw)}
 bp,e:=bulk.BuildPlan(bulk.Manifest{Members:[]bulk.Descriptor{d}},bulk.MaxWireBytes);if e!=nil{t.Fatal(e)}
 if _,e=store.PreserveBulk(ctx,bytes.NewReader(raw),bp);e!=nil{t.Fatal(e)}
 key,e:=sensoringest.ReadyKey(sensor.SensorID,sensoringest.Observations,d.BatchID);if e!=nil{t.Fatal(e)}
 if _,e=a.commitDirectFixture(ctx,ready,key,sensor,2,liveProjectionSourceBytes);e!=nil{t.Fatal(e)}
 if e=v.verifyAndPublish(ctx,ready,root,key,sensor,2,liveProjectionSourceBytes);e!=nil{t.Fatal(e)}
 got,e:=c.commit(ctx,ready,root,key,sensor);if e!=nil||got.Summarized!=0||got.Individual!=3||got.Replay{t.Fatal(got,e)}
 again,e:=c.commit(ctx,ready,root,key,sensor);if e!=nil||!again.Replay{t.Fatal(again,e)}
 meta,e:=sensoringest.ReadReadyReceipt(ready,key);if e!=nil{t.Fatal(e)}
 plan,e:=liveOriginalPlan(meta,key,sensor);if e!=nil{t.Fatal(e)}
 var n int;var equal bool
 if e=conn.QueryRow(ctx,"SELECT count(*) FROM pathfinder_c_retained.observation_event WHERE batch_id=$1::uuid",plan.BatchUUID).Scan(&n);e!=nil||n!=3{t.Fatal(n,e)}
 for _,name:=range names{
  q:="SELECT NOT EXISTS((SELECT d.* FROM pathfinder_a_stage."+name+" d JOIN pathfinder_a_stage.sensor_observation o ON d.observation_at=o.observed_at AND d.observation_id=o.observation_id WHERE o.batch_id=$1::uuid EXCEPT ALL SELECT * FROM pathfinder_c_retained."+name+") UNION ALL (SELECT * FROM pathfinder_c_retained."+name+" EXCEPT ALL SELECT d.* FROM pathfinder_a_stage."+name+" d JOIN pathfinder_a_stage.sensor_observation o ON d.observation_at=o.observed_at AND d.observation_id=o.observation_id WHERE o.batch_id=$1::uuid))"
  if e=conn.QueryRow(ctx,q,plan.BatchUUID).Scan(&equal);e!=nil||!equal{t.Fatal(name,equal,e)}
 }
 var contract string
 if e=conn.QueryRow(ctx,"SELECT pathfinder_c_retained.retained_contract()").Scan(&contract);e!=nil{t.Fatal(e)}
 if e=c.publishCommitted(ctx,ready,root,croot,key,contract,sensor);e!=nil{t.Fatal(e)}
 reclaimer,e:=prepareRelationalAReclaimer(ctx,conn);if e!=nil{t.Fatal(e)}
 cleaned,e:=reclaimer.reclaim(ctx,ready,root,croot,key,contract,sensor);if e!=nil||cleaned.Removed!=3{t.Fatal(cleaned,e)}
 if e=conn.QueryRow(ctx,"SELECT count(*) FROM pathfinder_a_stage.sensor_observation WHERE batch_id=$1::uuid",plan.BatchUUID).Scan(&n);e!=nil||n!=0{t.Fatal(n,e)}
 if e=conn.QueryRow(ctx,"SELECT count(*) FROM pathfinder_c_retained.observation_event WHERE batch_id=$1::uuid",plan.BatchUUID).Scan(&n);e!=nil||n!=3{t.Fatal(n,e)}
 // Mixed original: exact childless UDP and typed LLDP each contribute
 // one eligible and one expired primary record. Keep the real B proof.
 lateDay:=time.Date(2026,9,1,12,0,0,0,time.UTC)
 eligibleDay:=time.Date(2026,12,8,12,0,0,0,time.UTC)
 var mixed []byte
 for _,at:=range []time.Time{lateDay,eligibleDay}{
  o:=v5.New();o.SensorID=sensor.SensorID;o.ObservedAt=at
  o.Observed.Network.Protocol="udp";o.Observed.Network.Family="ipv4"
  o.Observed.Network.SourceIP="192.0.2.1";o.Observed.Network.DestinationIP="192.0.2.2"
  o.Observed.Transport.SourcePort=12345;o.Observed.Transport.DestinationPort=12346
  line,x:=retainedFixtureV7(o);if x!=nil{t.Fatal(x)};mixed=append(mixed,line...);mixed=append(mixed,'\n')
  rec:=v6.Record{SchemaVersion:v6.Version,SensorID:sensor.SensorID,Kind:"other_l2",Ethernet:v5.Ethernet{EtherType:"lldp"}}
  line,x=v7.AppendNative(nil,&rec,protocol.FrameProtocols{State:protocol.Complete,LLDP:&protocol.LLDP{State:protocol.Truncated,TLVs:[]protocol.LLDPTLV{}}},at.Add(time.Second));if x!=nil{t.Fatal(x)}
  mixed=append(mixed,line...);mixed=append(mixed,'\n')
 }
 mb:=sensoringest.Batch{SensorID:sensor.SensorID,Stream:sensoringest.Observations,SchemaVersion:"7",BatchID:"c-v7-terminal-mixed",Payload:mixed}
 if _,e=preserveRetainedObservationFixture(ctx,store,mb);e!=nil{t.Fatal(e)}
 mk,e:=sensoringest.ReadyKey(sensor.SensorID,mb.Stream,mb.BatchID);if e!=nil{t.Fatal(e)}
 if _,e=a.commitDirectFixture(ctx,ready,mk,sensor,2,liveProjectionSourceBytes);e!=nil{t.Fatal(e)}
 if e=v.verifyAndPublish(ctx,ready,root,mk,sensor,2,liveProjectionSourceBytes);e!=nil{t.Fatal(e)}
 mm,e:=sensoringest.ReadReadyReceipt(ready,mk);if e!=nil{t.Fatal(e)}
 mp,e:=liveOriginalPlan(mm,mk,sensor);if e!=nil{t.Fatal(e)}
 bp2,e:=sensoringest.ReadCorrelationVerificationProof(root,mk,mm);if e!=nil{t.Fatal(e)}
 pin:=strings.TrimSuffix(string(bp2),"\n")
 attempt:=func(missing bool){
  t.Helper();tx,x:=conn.Begin(ctx);if x!=nil{t.Fatal(x)};defer tx.Rollback(ctx)
  if _,x=tx.Exec(ctx,"SELECT pg_advisory_xact_lock(hashtextextended($1,0))",retention.RetainedMaintenanceKey);x!=nil{t.Fatal(x)}
  if x=lockBulkOriginals(ctx,tx,[]sensorsor.BatchSQL{mp});x!=nil{t.Fatal(x)}
  if _,x=tx.Exec(ctx,"UPDATE pathfinder_c_retained.creation_floor SET first_day='2026-09-10'");x!=nil{t.Fatal(x)}
  q:="SELECT summarized,individual,expired,replay FROM pathfinder_c_retained.commit_v7($1::uuid,$2)"
  var summary,individual,expired int64;var replay bool
  x=tx.QueryRow(ctx,q,mp.BatchUUID,pin).Scan(&summary,&individual,&expired,&replay)
  if missing{if !retention.IsRetainedPartitionMissing(x){t.Fatal("missing day not deferred",x)};return}
  if x!=nil||summary!=1||individual!=1||expired!=2||replay{t.Fatal(summary,individual,expired,replay,x)}
  if x=tx.QueryRow(ctx,q,mp.BatchUUID,pin).Scan(&summary,&individual,&expired,&replay);x!=nil||summary!=1||individual!=1||expired!=2||!replay{t.Fatal(summary,individual,expired,replay,x)}
  var kept,child,old int64
  if x=tx.QueryRow(ctx,`SELECT (SELECT count(*) FROM pathfinder_c_retained.observation_event WHERE batch_id=$1::uuid),
   (SELECT count(*) FROM pathfinder_c_retained.sensor_observation_lldp d JOIN pathfinder_c_retained.observation_event o ON d.observation_at=o.observed_at AND d.observation_id=o.observation_id WHERE o.batch_id=$1::uuid),
   (SELECT count(*) FROM pathfinder_c_retained.observation_summary WHERE bucket_start_ns<$2)`,mp.BatchUUID,lateDay.AddDate(0,0,1).UnixNano()).Scan(&kept,&child,&old);x!=nil||kept!=1||child!=1||old!=0{t.Fatal(kept,child,old,x)}
  // Shared readback now recognizes exact terminal coverage.
  d,x:=readCommittedDisposition(ctx,tx,mm,mk,contract,sensor,pin,mp.BatchUUID)
  if x!=nil||d.SummarizedRecords!=1||d.IndividualRecords!=1||d.ExpiredRecords!=2{t.Fatal(d,x)}
  // Roll back temporary floor and coverage; separate runtime acceptance
  // exercises durable publication and both reclamation authorities.
 }
 attempt(true)
 provisionObservationFixture(t,ctx,conn,eligibleDay)
 attempt(false)

}
