//go:build pathfinder_pg18_integration

package sensorc1

import(
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "fmt"
 "io"
 "os"
 "path/filepath"
 "testing"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
)

// Repeat an immutable fixture without constructing a full batch-sized
// buffer. Each invocation is independent, including exact replay.
type repeatedLargeRecord struct{line []byte;remaining,offset int}
func(r *repeatedLargeRecord)Read(p []byte)(int,error){
 n:=0
 for len(p)>0&&r.remaining>0{
  k:=copy(p,r.line[r.offset:]);n+=k;p=p[k:];r.offset+=k
  if r.offset==len(r.line){r.remaining--;r.offset=0}
 }
 if n==0{return 0,io.EOF};return n,nil
}
func TestActualPostgres18LargeManagedOriginal(t *testing.T){testLargeManagedOriginal(t,25001,false)}
func TestActualPostgres18MillionManagedOriginal(t *testing.T){testLargeManagedOriginal(t,1000000,true)}
func testLargeManagedOriginal(t *testing.T,count int,mixed bool){
 requireIntegration(t)
 ctx,cancel:=context.WithTimeout(context.Background(),600*time.Second);defer cancel()
 socket:=filepath.Join(os.Getenv("RUNNER_TEMP"),"pathfinder-pg18-socket")
 // Preserve the original diagnostic fixture identity; only the new
 // full-size test needs its own sensor key.
 sensorKey:="ci-large-managed"
 if mixed{sensorKey=fmt.Sprintf("ci-large-%d",count)}
 sensor:=LiveSensor{SensorID:sensorKey,SensorUUID:sensorsor.ID(sensorKey,sensorUUID)}
 pgAdminIntegration(t,fmt.Sprintf("INSERT INTO pathfinder.sensor(sensor_id,sensor_key,sensor_type,display_name) VALUES ('%s','%s','unifi','Large original');",sensor.SensorUUID,sensor.SensorID))
 dir:=filepath.Join(t.TempDir(),"ready");if e:=os.Mkdir(dir,0750);e!=nil{t.Fatal(e)}
 if e:=os.Chmod(dir,0750);e!=nil{t.Fatal(e)}
 store,e:=sensoringest.OpenReadyCustodyV6(dir);if e!=nil{t.Fatal(e)}
 w,e:=OpenLocalPGWriter(ctx,socket,"pathfinder_app",CloneWriteAuthorization,true);if e!=nil{t.Fatal(e)};defer w.Close(ctx)
 b,e:=OpenLocalPGVerifier(ctx,socket,"pathfinder_c1_verifier",true);if e!=nil{t.Fatal(e)};defer b.Close(ctx)
 // The database limit is verified with actual transactional inserts.
 // Metadata-only boundary probes never enter durable evidence.
 pgAdminIntegration(t,fmt.Sprintf(`DO $bounds$
 DECLARE n bigint;
 BEGIN
  FOREACH n IN ARRAY ARRAY[0::bigint,1000001::bigint] LOOP
   BEGIN
    INSERT INTO pathfinder.sensor_batch(sensor_id,stream,wire_batch_id,schema_version,payload_sha256,payload_bytes,record_count,preserved_at,custody_reference,first_observed_at,last_observed_at)
    VALUES('%s','observations','invalid-'||n,'6',repeat('0',64),1,n,now(),'boundary',now(),now());
    RAISE EXCEPTION 'invalid count admitted: %%',n;
   EXCEPTION WHEN check_violation THEN
    IF SQLERRM NOT LIKE '%%sensor_batch_managed_record_count_check%%' THEN RAISE; END IF;
   END;
  END LOOP;
 END $bounds$;`,sensor.SensorUUID))
 pgAdminIntegration(t,fmt.Sprintf("BEGIN; INSERT INTO pathfinder.sensor_batch(sensor_id,stream,wire_batch_id,schema_version,payload_sha256,payload_bytes,record_count,preserved_at,custody_reference,first_observed_at,last_observed_at) VALUES('%s','observations','max-count','6',repeat('0',64),1,1000000,now(),'boundary',now(),now()); ROLLBACK;",sensor.SensorUUID))
 // Cross both original legacy thresholds with actual receiver streaming
 // custody, then use A and independent B against one original SQL identity.
 o:=v5.New();o.SensorID=sensor.SensorID;o.ObservedAt=time.Date(2026,11,20,10,0,0,123,time.UTC)
 o.Observed.Network.Protocol="tcp";o.Observed.Network.SourceIP="192.0.2.1"
 o.Observed.DNS.Questions=[]v5.DNSQuestion{{Name:"large.example",Type:"A"}}
 raw,e:=v6.Encode(o);if e!=nil{t.Fatal(e)}
 line:=append(raw,'\n')
 cycle:=line; repeats:=count
 lastObserved:=o.ObservedAt
 if mixed{
  if count%4!=0{t.Fatal("mixed count not divisible by four")}
  // Keep one DNS observation and three ordinary protocol observations
  // in each cycle, within the actual 1 GiB safety ceiling.
  for i,proto:=range []string{"tcp","udp","icmp"}{
   p:=o;p.Observed.DNS=v5.New().Observed.DNS
   p.Observed.Network.Protocol=proto;p.ObservedAt=o.ObservedAt.Add(time.Duration(i+1)*time.Nanosecond)
   lastObserved=p.ObservedAt
   b,e:=v6.Encode(p);if e!=nil{t.Fatal(e)};cycle=append(cycle,b...);cycle=append(cycle,'\n')
  }
  repeats=count/4
 }
 if len(cycle)*repeats<=bulk.MaxBufferedMemberBytes||len(cycle)*repeats>bulk.MaxMemberBytes{t.Fatal("fixture outside intended managed bounds",len(cycle)*repeats)}
 reader:=func()io.Reader{return &repeatedLargeRecord{line:cycle,remaining:repeats}}
 h:=sha256.New();n,e:=io.Copy(h,reader());if e!=nil{t.Fatal(e)}
 sum:=hex.EncodeToString(h.Sum(nil));wire:=fmt.Sprintf("large-%d",count)
 d:=bulk.Descriptor{SensorID:sensor.SensorID,Stream:"observations",SchemaVersion:"6",BatchID:wire,PayloadSHA256:sum,PayloadBytes:int(n),RecordCount:count,Encoding:"identity",EncodedSHA256:sum,EncodedBytes:int(n)}
 plan,e:=bulk.BuildPlan(bulk.Manifest{Members:[]bulk.Descriptor{d}},bulk.MaxWireBytes);if e!=nil{t.Fatal(e)}
 receiverStarted:=time.Now()
 for i:=0;i<2;i++{
  got,e:=store.PreserveBulk(ctx,reader(),plan);if e!=nil||len(got)!=1||got[0].RecordCount!=count||got[0].AlreadyPreserved!=(i==1){t.Fatal("custody",i,got,e)}
 }
 receiverElapsed:=time.Since(receiverStarted)
 key,e:=sensoringest.ReadyKey(sensor.SensorID,sensoringest.Observations,wire);if e!=nil{t.Fatal(e)}
 if _,_,e=sensoringest.ReadReady(dir,key);e==nil{t.Fatal("legacy reader admitted oversized original")}
 meta,e:=sensoringest.ReadReadyReceipt(dir,key);if e!=nil||!meta.HasObservedRange()||!meta.FirstObservedAt.Equal(o.ObservedAt)||!meta.LastObservedAt.Equal(lastObserved){t.Fatal("missing exact receiver timestamp range",meta,e)}
 started:=time.Now()
 result,e:=w.commitLiveRelational(ctx,dir,key,sensor,liveProjectionRecords,liveProjectionSourceBytes)
 if e!=nil||result.NewBatches!=1||result.NewRecords!=int64(count)||result.CopyCalls<7{t.Fatalf("A %+v %v",result,e)}
 aElapsed:=time.Since(started)
 t.Logf("PATHFINDER_A_PHASES records=%d windows=%d rows=%d copy_calls=%d copy_estimated_bytes=%d summary=%s source_projection=%s copy_preparation=%s inspect=%s register=%s copy=%s completion=%s commit=%s transaction=%s total=%s",count,result.ProjectionWindows,result.EvidenceRows,result.CopyCalls,result.CopyBytes,result.SourceSummaryTime,result.SourceProjectionTime,result.CopyPreparationTime,result.InspectTime,result.MetadataTime,result.CopyTime,result.CompletionTime,result.CommitTime,result.TransactionTime,aElapsed)
 for _,name:=range localOrder(true){if m,ok:=result.CopyTables[name];ok{t.Logf("PATHFINDER_A_TABLE table=%s rows=%d calls=%d estimated_bytes=%d copy=%s",name,m.Rows,m.Calls,m.Bytes,m.Time)}}
 if result.ProjectionWindows<2||result.SourceSummaryTime<=0||result.SourceProjectionTime<=0||result.CopyTime<=0||result.CopyPreparationTime<0{t.Fatalf("invalid phase accounting %+v",result)}
 started=time.Now()
 if e=b.verifyLiveRelational(ctx,dir,key,sensor,liveProjectionRecords,liveProjectionSourceBytes);e!=nil{t.Fatal(e)}
 bElapsed:=time.Since(started)
 result,e=w.commitLiveRelational(ctx,dir,key,sensor,liveProjectionRecords,liveProjectionSourceBytes)
 if e!=nil||result.ReplayedBatches!=1||result.ReplayedRecords!=int64(count)||result.CopyCalls!=0{t.Fatalf("replay %+v %v",result,e)}
 var batches,parents,complete int64
 id:=sensorsor.ID("receiver-live-batch-v1",sensor.SensorUUID,"observations",wire)
 if e=b.conn.QueryRow(ctx,`SELECT
 (SELECT count(*) FROM pathfinder.sensor_batch WHERE batch_id=$1::text::uuid AND record_count=$2),
 (SELECT count(*) FROM pathfinder.sensor_observation WHERE batch_id=$1::text::uuid),
 (SELECT indexed_record_count FROM pathfinder.sensor_batch_index_completion WHERE batch_id=$1::text::uuid)`,id,int64(count)).Scan(&batches,&parents,&complete);e!=nil||batches!=1||parents!=int64(count)||complete!=int64(count){t.Fatal(batches,parents,complete,e)}
 expectedDNS:=int64(count);if mixed{expectedDNS=int64(count/4)}
 var questions int64
 if e=b.conn.QueryRow(ctx,`SELECT count(*) FROM pathfinder.sensor_dns_question q JOIN pathfinder.sensor_observation o ON o.observed_at=q.observation_at AND o.observation_id=q.observation_id WHERE o.batch_id=$1::text::uuid`,id).Scan(&questions);e!=nil||questions!=expectedDNS{t.Fatal("DNS child count",questions,expectedDNS,e)}
 if bytes.Count(cycle,[]byte{'\n'})*repeats!=count{t.Fatal("fixture framing")}
 t.Logf("PATHFINDER_LARGE_ORIGINAL_PASS records=%d bytes=%d A=%s B=%s original_batches=%d receiver_plus_replay=%s dns_questions=%d",count,n,aElapsed,bElapsed,batches,receiverElapsed,questions)
}
