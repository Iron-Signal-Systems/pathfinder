package sensorc1

import (
 "context"
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 "github.com/jackc/pgx/v5"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/retention"
)
func TestRelationalCV7SummaryPostgres(t *testing.T){
 dsn:=os.Getenv("PF_A_STAGE_DSN");if dsn==""{t.Skip("disposable fixture required")}
 ctx:=context.Background();conn,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer conn.Close(ctx)
 provisionObservationFixture(t,ctx,conn,time.Date(2026,12,6,0,0,0,0,time.UTC))
 // Earlier wireless fixture drops old batch constraints and disables its
 // floor only in disposable CI. New fixture uses registered wired sensor.
 sensor:=LiveSensor{SensorID:sensorID,SensorUUID:sensorUUID}
 a,e:=prepareRelationalAStage(ctx,conn);if e!=nil{t.Fatal(e)}
 bc,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer bc.Close(ctx)
 if _,e=bc.Exec(ctx,"SET ROLE pf_stage_test_b; SET default_transaction_read_only=on");e!=nil{t.Fatal(e)}
 v,e:=prepareRelationalBStage(ctx,bc);if e!=nil{t.Fatal(e)}
 c,e:=prepareRelationalCStage(ctx,conn);if e!=nil{t.Fatal(e)}
 dir,root,croot:=filepath.Join(t.TempDir(),"ready"),filepath.Join(t.TempDir(),"proof"),filepath.Join(t.TempDir(),"completion")
 for _,p:=range []string{dir,root,croot}{if e=os.Mkdir(p,0750);e!=nil{t.Fatal(e)}}
 custody,e:=sensoringest.OpenReadyCustodyV7(dir);if e!=nil{t.Fatal(e)}
 var contract string
 if e=conn.QueryRow(ctx,"SELECT pathfinder_c_retained.retained_contract()").Scan(&contract);e!=nil{t.Fatal(e)}
 if e=custody.EnableCorrelationRetirementCandidate(sensoringest.CorrelationRetirementConfig{BRoot:root,CRoot:croot,ContractSHA256:contract});e!=nil{t.Fatal(e)}
 // Repeated UDP tuple plus distinct captured length and a DNS event.
 o:=v5.New();o.SensorID=sensorID;o.Observed.Network.Protocol="udp";o.Observed.Network.Family="ipv4"
 o.Observed.Network.SourceIP="192.0.2.1";o.Observed.Network.DestinationIP="192.0.2.2";o.Observed.Transport.SourcePort=12345;o.Observed.Transport.DestinationPort=12346
 var payload []byte
 for i:=0;i<4;i++{
  o.ObservedAt=time.Unix(1796515200+int64(i),123).UTC()
  if i==2{o.Observed.CapturedLength=100}
  if i==3{o.Observed.DNS.Questions=[]v5.DNSQuestion{{Name:"example.org",Type:"A"}}}
  raw,x:=retainedFixtureV7(o);if x!=nil{t.Fatal(x)};payload=append(payload,raw...);payload=append(payload,'\n')
 }
 batch:=sensoringest.Batch{SensorID:sensorID,Stream:sensoringest.Observations,SchemaVersion:"7",BatchID:"c-stage-v7-summary",Payload:payload}
 bad:=batch;bad.SchemaVersion="6"
 if _,e=preserveRetainedObservationFixture(ctx,custody,bad);e==nil{t.Fatal("V6 accepted by retained receiver")}
 if _,e=custody.Preserve(bad);e==nil{t.Fatal("V6 accepted on direct path")}
 if _,e=preserveRetainedObservationFixture(ctx,custody,batch);e!=nil{t.Fatal(e)}
 key,e:=sensoringest.ReadyKey(sensorID,batch.Stream,batch.BatchID);if e!=nil{t.Fatal(e)}
 opts:=relationalDispatchOptions{ReadyRoot:dir,BRoot:root,CRoot:croot,Contract:contract,MaxRecords:2,MaxBytes:liveProjectionSourceBytes,WirelessRecords:1}
 da:=relationalDispatch{role:relationalRoleA,opts:opts,a:a}
 dc:=relationalDispatch{role:relationalRoleC,opts:opts,c:c}
 if _,e=dc.processDirectFixture(ctx,key,sensor);e==nil{t.Fatal("C dispatch accepted before A/B")}
 astate,bstate,cstate:=t.TempDir(),t.TempDir(),t.TempDir()
 if p:=scanRetainedFixture(t,dsn,opts,relationalRoleB,sensor,bstate);p.Deferred!=1||p.Completed!=0{t.Fatal("B before A",p)}
 if p:=scanRetainedFixture(t,dsn,opts,relationalRoleC,sensor,cstate);p.Deferred!=1||p.Completed!=0{t.Fatal("C before B",p)}
 if p:=scanRetainedFixture(t,dsn,opts,relationalRoleA,sensor,astate);p.Completed!=1||p.Records!=4{t.Fatal(p)}
 if p:=scanRetainedFixture(t,dsn,opts,relationalRoleA,sensor,astate);p.Completed!=0||p.Records!=0{t.Fatal("A repeated scheduling",p)}
 if result,e:=da.processDirectFixture(ctx,key,sensor);e!=nil||!result.Replay{t.Fatal(result,e)}
 if _,e=c.commit(ctx,dir,root,key,sensor);e==nil{t.Fatal("C accepted without B")}
 if os.Getenv("PF_A_SLOT_LAB")=="1"{
  meta,x:=sensoringest.ReadReadyReceipt(dir,key);if x!=nil{t.Fatal(x)}
  if _,x=lookupSlotLab(ctx,conn,meta,sensor);x==nil||x.Error()!="committed original has no native slot membership"{t.Fatal("native dispatch admitted direct-table original",x)}
 }
 if p:=scanRetainedFixture(t,dsn,opts,relationalRoleB,sensor,bstate);p.Completed!=1||p.Records!=4{t.Fatal(p)}
 if e=c.publishCommitted(ctx,dir,root,croot,key,contract,sensor);e==nil{t.Fatal("C proof before commit")}
 if n,e:=custody.ReapVerified(root);e!=nil||n!=0{t.Fatal("B-only retirement",n,e)}
 got,e:=c.commit(ctx,dir,root,key,sensor);if e!=nil||got.Summarized!=3||got.Individual!=1||got.Replay{t.Fatal(got,e)}
 again,e:=c.commit(ctx,dir,root,key,sensor);if e!=nil||!again.Replay||again.Summarized!=3||again.Individual!=1{t.Fatal(again,e)}
 var facts,groups,total,events,children int
 if e=conn.QueryRow(ctx,"SELECT (SELECT count(*) FROM pathfinder_c_retained.observation_fact),(SELECT count(*) FROM pathfinder_c_retained.observation_summary),(SELECT sum(occurrence_count) FROM pathfinder_c_retained.observation_summary),(SELECT count(*) FROM pathfinder_c_retained.observation_event),(SELECT count(*) FROM pathfinder_c_retained.observation_dns_question)").Scan(&facts,&groups,&total,&events,&children);e!=nil||facts!=2||groups!=2||total!=3||events!=1||children!=1{t.Fatal(facts,groups,total,events,children,e)}
 // Simulate restart after C COMMIT before external proof publication.
 if n,e:=custody.ReapVerified(root);e!=nil||n!=0{t.Fatal("retired before C publication",n,e)}
 rc,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer rc.Close(ctx)
 if _,e=rc.Exec(ctx,"SET ROLE pf_retained_reclaim");e!=nil{t.Fatal(e)}
 reclaimer,e:=prepareRelationalAReclaimer(ctx,rc);if e!=nil{t.Fatal(e)}
 reclaimOpts:=LiveOptions{Side:"reclaim",Sensor:sensor}
 reclaimCtx,cancelReclaim:=context.WithTimeout(ctx,30*time.Second);defer cancelReclaim()
 cursor:=relationalReclaimCursor{}
 // Earlier fixture originals have no C coverage. A bounded page must
 // defer them and eventually reach this committed but unpublished C.
 var deferred int64
 for i:=0;i<100;i++{
  p,x:=reclaimer.reclaimPass(reclaimCtx,reclaimOpts,opts,&cursor,1);if x!=nil||p.Examined>1||p.Completed!=0{t.Fatal(p,x)}
  deferred+=p.Deferred
  if cursor.At.IsZero(){break}
 }
 if deferred==0{t.Fatal("unpublished C was not deferred")}
 if os.Getenv("PF_A_SLOT_LAB")=="1"{exerciseSlotLab(t,ctx,conn,opts,key,sensor,batch.BatchID,false)}

 if p:=scanRetainedFixture(t,dsn,opts,relationalRoleC,sensor,cstate);p.Completed!=1||p.Records!=4{t.Fatal(p)}
 if p:=scanRetainedFixture(t,dsn,opts,relationalRoleC,sensor,cstate);p.Completed!=0||p.Records!=0{t.Fatal("C repeated scheduling",p)}
 if e=c.publishCommitted(ctx,dir,root,croot,key,contract,sensor);e!=nil{t.Fatal("publication retry",e)}
 meta,e:=sensoringest.ReadReadyReceipt(dir,key);if e!=nil{t.Fatal(e)}
 proof,e:=sensoringest.ReadCorrelationCompletion(croot,key,meta,contract);if e!=nil||proof.SummarizedRecords!=3||proof.IndividualRecords!=1{t.Fatal(proof,e)}
 if _,e=reclaimer.reclaim(ctx,dir,root,croot,key,strings.Repeat("f",64),sensor);e==nil{t.Fatal("wrong contract reclaimed")}
 // Receiver retires first; SQL discovery must still find and reclaim A.
 if n,e:=custody.ReapVerified(root);e!=nil||n!=1{t.Fatal("B+C retirement",n,e)}
 if os.Getenv("PF_A_SLOT_LAB")=="1"{exerciseSlotLab(t,ctx,conn,opts,key,sensor,batch.BatchID,true)}
 cursor=relationalReclaimCursor{}
 var removed int64
 for i:=0;i<100;i++{
  p,x:=reclaimer.reclaimPass(reclaimCtx,reclaimOpts,opts,&cursor,1);if x!=nil||p.Examined>1{t.Fatal(p,x)}
  removed+=p.Records
  if cursor.At.IsZero(){break}
 }
 if removed!=4{t.Fatal("retired original not reclaimed",removed)}
 // A repeat sweep must never schedule the reclaimed original again.
 cursor=relationalReclaimCursor{}
 for i:=0;i<100;i++{
  p,x:=reclaimer.reclaimPass(reclaimCtx,reclaimOpts,opts,&cursor,1);if x!=nil||p.Completed!=0||p.Records!=0{t.Fatal(p,x)}
  if cursor.At.IsZero(){break}
 }
 var staged,child int
 if e=conn.QueryRow(ctx,"SELECT (SELECT count(*) FROM pathfinder_a_stage.sensor_observation WHERE batch_id=(SELECT batch_id FROM pathfinder.sensor_batch WHERE wire_batch_id='c-stage-v7-summary')),(SELECT count(*) FROM pathfinder_a_stage.sensor_dns_question d JOIN pathfinder_a_stage.sensor_observation o ON d.observation_id=o.observation_id AND d.observation_at=o.observed_at WHERE o.batch_id=(SELECT batch_id FROM pathfinder.sensor_batch WHERE wire_batch_id='c-stage-v7-summary'))").Scan(&staged,&child);e!=nil||staged!=0||child!=0{t.Fatal(staged,child,e)}
 if e=v.verifyAndPublish(ctx,dir,root,key,sensor,2,liveProjectionSourceBytes);e!=nil{t.Fatal("B reclaimed replay",e)}
 cleaned,e:=reclaimer.reclaim(ctx,dir,root,croot,key,contract,sensor);if e!=nil||cleaned.Removed!=0||!cleaned.Replay{t.Fatal("retired reclamation replay",cleaned,e)}
 if e=conn.QueryRow(ctx,"SELECT (SELECT sum(occurrence_count) FROM pathfinder_c_retained.observation_summary),(SELECT count(*) FROM pathfinder_c_retained.observation_event)").Scan(&total,&events);e!=nil||total!=3||events!=1{t.Fatal("retained C changed",total,events,e)}
 if ok,e:=sensoringest.RetiredComplete(dir,key);e!=nil||!ok{t.Fatal(ok,e)}
 if receipt,e:=preserveRetainedObservationFixture(ctx,custody,batch);e!=nil||!receipt.AlreadyPreserved{t.Fatal(receipt,e)}
 if _,e=os.Stat(filepath.Join(dir,key+".ndjson"));!os.IsNotExist(e){t.Fatal("recreated retired payload",e)}
}

func provisionObservationFixture(t *testing.T,ctx context.Context,conn *pgx.Conn,day time.Time){
 t.Helper()
 bounded,cancel:=context.WithTimeout(ctx,90*time.Second);defer cancel()
 spaces:=map[string]retention.Tier{"pg_default":retention.Fast,"pf_fixture_warm":retention.Warm,"pf_fixture_cold":retention.Cold}
 if _,e:=retention.ProvisionRetainedDay(bounded,conn,spaces,"observations",day.UTC().Truncate(24*time.Hour));e!=nil{t.Fatal(e)}
}
